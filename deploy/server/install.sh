#!/usr/bin/env bash
# Install or update ChargeSpot on Rocky Linux 8/9 (AWS EC2). Run from the unpacked release:
#
#   sudo ./install.sh --domain ev.example.com --email you@example.com   # HTTPS with Let's Encrypt
#   sudo ./install.sh                                                   # HTTP on the server's IP (testing only)
#
# Options:
#   --domain NAME       public host name (DNS A record must already point at this server)
#   --email ADDRESS     for Let's Encrypt expiry notices (required with --domain)
#   --admin-domain NAME serve the admin panel on its own host name (e.g. admin.ev.example.com;
#                       DNS must point here too). Needs --domain, and a release whose admin
#                       panel was built for it (install-from-git.sh does this automatically).
#                       Without it, the admin panel is at https://DOMAIN/admin/.
#   --sample-stations   first install only: also load the fictional demo stations
#
# First install: installs PostgreSQL 16 + PostGIS, nginx and certbot, creates the database and
# secrets, loads the vehicle catalog and asks for the first admin account (or reads
# ADMIN_EMAIL / ADMIN_NAME / ADMIN_PASSWORD from the environment).
# Later runs: replace the app files, apply new database migrations and restart. Data and
# secrets are kept. Safe to run again.
set -euo pipefail
cd /tmp # so "sudo -u postgres" can read the working directory

MIGRATE_VERSION=v4.18.3
APP=/opt/chargespot
ETC=/etc/chargespot
ENV_FILE=$ETC/api.env
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

DOMAIN=""
ADMIN_DOMAIN=""
LE_EMAIL=""
SAMPLE_STATIONS=no
while [[ $# -gt 0 ]]; do
  case "$1" in
    --domain) DOMAIN="${2:-}"; shift 2 ;;
    --email) LE_EMAIL="${2:-}"; shift 2 ;;
    --admin-domain) ADMIN_DOMAIN="${2:-}"; shift 2 ;;
    --sample-stations) SAMPLE_STATIONS=yes; shift ;;
    -h|--help) sed -n '2,17p' "$0"; exit 0 ;;
    *) echo "Unknown option: $1 (see --help)"; exit 1 ;;
  esac
done

step() { printf '\n\033[1;32m==> %s\033[0m\n' "$*"; }
warn() { printf '\033[1;33mWARNING: %s\033[0m\n' "$*"; }
die() { printf '\033[1;31mERROR: %s\033[0m\n' "$*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "run with sudo"
[[ -f /etc/os-release ]] && . /etc/os-release
[[ "${ID:-}" == "rocky" || "${ID_LIKE:-}" == *rhel* ]] || die "this script is for Rocky Linux (found ${PRETTY_NAME:-unknown})"
EL=${VERSION_ID%%.*}
[[ "$EL" == 8 || "$EL" == 9 ]] || die "Rocky Linux 8 or 9 is required (found $VERSION_ID)"
[[ -n "$DOMAIN" && -z "$LE_EMAIL" ]] && die "--email is required with --domain (Let's Encrypt)"
[[ -n "$ADMIN_DOMAIN" && -z "$DOMAIN" ]] && die "--admin-domain needs --domain too"
[[ -n "$ADMIN_DOMAIN" && "$ADMIN_DOMAIN" == "$DOMAIN" ]] && die "--admin-domain must differ from --domain"

case "$(uname -m)" in
  x86_64) ARCH=amd64; RPM_ARCH=x86_64 ;;
  aarch64) ARCH=arm64; RPM_ARCH=aarch64 ;;
  *) die "unsupported CPU $(uname -m)" ;;
esac
[[ "$(cat "$HERE/ARCH")" == "$ARCH" ]] || die "this release was built for $(cat "$HERE/ARCH") but the server is $ARCH. Rebuild with: deploy\\build-release.ps1 -Arch $ARCH"

FIRST_INSTALL=no
[[ -f "$ENV_FILE" ]] || FIRST_INSTALL=yes

# ---------------------------------------------------------------- packages
step "Installing packages (PostgreSQL 16 + PostGIS, nginx, certbot)"
dnf -y install epel-release dnf-plugins-core >/dev/null
if [[ "$EL" == 9 ]]; then dnf config-manager --set-enabled crb; else dnf config-manager --set-enabled powertools; fi
if ! rpm -q pgdg-redhat-repo >/dev/null 2>&1; then
  dnf -y install "https://download.postgresql.org/pub/repos/yum/reporpms/EL-${EL}-${RPM_ARCH}/pgdg-redhat-repo-latest.noarch.rpm" >/dev/null
fi
dnf -qy module disable postgresql >/dev/null 2>&1 || true
dnf -y install postgresql16-server postgresql16-contrib postgis34_16 nginx \
  policycoreutils-python-utils openssl tar curl certbot python3-certbot-nginx >/dev/null

# ---------------------------------------------------------------- database server
step "Starting PostgreSQL 16"
if [[ ! -f /var/lib/pgsql/16/data/PG_VERSION ]]; then
  /usr/pgsql-16/bin/postgresql-16-setup initdb
fi
# Local TCP connections use passwords (the default "ident" doesn't work for the app user).
sed -i -E 's/^(host\s+all\s+all\s+(127\.0\.0\.1\/32|::1\/128)\s+)ident\s*$/\1scram-sha-256/' /var/lib/pgsql/16/data/pg_hba.conf
systemctl enable postgresql-16 >/dev/null 2>&1
systemctl restart postgresql-16

# ---------------------------------------------------------------- config & secrets
set_env() { # set_env KEY VALUE: replace or append in $ENV_FILE
  if grep -q "^$1=" "$ENV_FILE"; then sed -i "s|^$1=.*|$1=$2|" "$ENV_FILE"; else echo "$1=$2" >>"$ENV_FILE"; fi
}

if [[ -n "$DOMAIN" ]]; then
  ORIGIN="https://$DOMAIN"; SERVER_NAME="$DOMAIN"; SECURE=true
else
  TOKEN=$(curl -fsS -m 3 -X PUT http://169.254.169.254/latest/api/token -H 'X-aws-ec2-metadata-token-ttl-seconds: 60' 2>/dev/null || true)
  PUBLIC_IP=$(curl -fsS -m 3 -H "X-aws-ec2-metadata-token: $TOKEN" http://169.254.169.254/latest/meta-data/public-ipv4 2>/dev/null || hostname -I | awk '{print $1}')
  ORIGIN="http://$PUBLIC_IP"; SERVER_NAME="_"; SECURE=false
fi

mkdir -p "$ETC"
if [[ "$FIRST_INSTALL" == yes ]]; then
  step "Creating secrets in $ENV_FILE"
  DB_PASSWORD=$(openssl rand -hex 24)
  umask 077
  cat >"$ENV_FILE" <<EOF
# ChargeSpot API settings. Edit, then: sudo systemctl restart chargespot-api
APP_ENV=production
HOST=127.0.0.1
PORT=4000
LOG_LEVEL=info
DATABASE_URL=postgres://chargespot:${DB_PASSWORD}@127.0.0.1:5432/chargespot?sslmode=disable
JWT_ACCESS_SECRET=$(openssl rand -hex 32)
JWT_REFRESH_SECRET=$(openssl rand -hex 32)
TRUSTED_PROXIES=127.0.0.1,::1
DISPLAY_TIMEZONE=Asia/Colombo
AUTH_RATE_PER_MINUTE=10
AUTH_RATE_BURST=5
CHARGING_SIM_SPEED=1
# Email. Without a working SMTP server, emails are logged as not sent (in-app notifications still work).
# Amazon SES example: SMTP_HOST=email-smtp.ap-south-1.amazonaws.com SMTP_PORT=587 plus SMTP_USERNAME / SMTP_PASSWORD.
SMTP_HOST=localhost
SMTP_PORT=25
SMTP_FROM=ChargeSpot <no-reply@${DOMAIN:-chargespot.local}>
SMTP_USERNAME=
SMTP_PASSWORD=
EOF
  umask 022
fi
# Public address (updated on every run, so re-running with --domain switches to HTTPS).
if [[ -n "$ADMIN_DOMAIN" ]]; then
  ADMIN_ORIGIN="https://$ADMIN_DOMAIN"
  set_env CORS_ORIGINS "$ORIGIN,$ADMIN_ORIGIN"   # also the WebSocket origin check
else
  ADMIN_ORIGIN="$ORIGIN/admin"
  set_env CORS_ORIGINS "$ORIGIN"
fi
set_env WEB_BASE_URL "$ORIGIN"
set_env ADMIN_BASE_URL "$ADMIN_ORIGIN"
set_env COOKIE_SECURE "$SECURE"
chmod 600 "$ENV_FILE"

# Only DATABASE_URL is needed here (the file is not sourced: values may contain spaces and <>).
DATABASE_URL=$(grep -m1 '^DATABASE_URL=' "$ENV_FILE" | cut -d= -f2-)
export DATABASE_URL
DB_PASSWORD=$(sed -E 's|^postgres://[^:]+:([^@]+)@.*|\1|' <<<"$DATABASE_URL")

# ---------------------------------------------------------------- database
step "Creating the database"
sudo -u postgres /usr/pgsql-16/bin/psql -v ON_ERROR_STOP=1 -q <<SQL
SELECT 'CREATE ROLE chargespot LOGIN' WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'chargespot')\gexec
ALTER ROLE chargespot WITH LOGIN PASSWORD '${DB_PASSWORD}';
SELECT 'CREATE DATABASE chargespot OWNER chargespot ENCODING ''UTF8'' TEMPLATE template0'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'chargespot')\gexec
\connect chargespot
CREATE EXTENSION IF NOT EXISTS postgis;
CREATE EXTENSION IF NOT EXISTS btree_gist;
CREATE EXTENSION IF NOT EXISTS citext;
ALTER DATABASE chargespot SET timezone TO 'UTC';
SQL

# ---------------------------------------------------------------- app files
step "Installing the app in $APP"
id chargespot >/dev/null 2>&1 || useradd --system --home-dir "$APP" --shell /sbin/nologin chargespot
systemctl stop chargespot-api 2>/dev/null || true
mkdir -p "$APP"
rm -rf "$APP/bin" "$APP/www" "$APP/migrations"
cp -r "$HERE/bin" "$HERE/www" "$HERE/migrations" "$APP/"
cp "$HERE/server/backup.sh" "$APP/bin/"
chmod 755 "$APP/bin/"*
chown -R root:root "$APP"
chmod -R a+rX "$APP"
cp "$HERE/VERSION" "$APP/VERSION"

if [[ ! -x /usr/local/bin/migrate ]] || ! /usr/local/bin/migrate -version 2>&1 | grep -q "${MIGRATE_VERSION#v}"; then
  step "Installing golang-migrate $MIGRATE_VERSION"
  tmp=$(mktemp -d)
  curl -fsSL "https://github.com/golang-migrate/migrate/releases/download/${MIGRATE_VERSION}/migrate.linux-${ARCH}.tar.gz" | tar -xz -C "$tmp"
  install -m 755 "$tmp/migrate" /usr/local/bin/migrate
  rm -rf "$tmp"
fi

step "Applying database migrations"
/usr/local/bin/migrate -path "$APP/migrations" -database "$DATABASE_URL" up

if [[ "$FIRST_INSTALL" == yes || ! -f "$ETC/.catalog-loaded" ]]; then
  step "Loading connector types and the vehicle catalog"
  seed_args=(-catalog-only)
  [[ "$SAMPLE_STATIONS" == yes ]] && seed_args+=(-sample-stations)
  "$APP/bin/chargespot-seed" "${seed_args[@]}"
  touch "$ETC/.catalog-loaded"
fi

# ---------------------------------------------------------------- first admin
admin_count=$(sudo -u postgres /usr/pgsql-16/bin/psql -d chargespot -tAc "SELECT count(*) FROM users WHERE role = 'admin' AND status = 'active'")
if [[ "$admin_count" == 0 ]]; then
  step "Creating the first admin account"
  if [[ -z "${ADMIN_EMAIL:-}" ]]; then read -rp "Admin email: " ADMIN_EMAIL; fi
  if [[ -z "${ADMIN_NAME:-}" ]]; then read -rp "Admin full name: " ADMIN_NAME; fi
  while [[ -z "${ADMIN_PASSWORD:-}" ]]; do
    read -rsp "Admin password (8+ characters, a letter and a number): " p1; echo
    read -rsp "Repeat the password: " p2; echo
    if [[ "$p1" == "$p2" ]]; then ADMIN_PASSWORD="$p1"; else echo "The passwords don't match, try again."; fi
  done
  ADMIN_PASSWORD="$ADMIN_PASSWORD" "$APP/bin/chargespot-seed" -admin-email "$ADMIN_EMAIL" -admin-name "${ADMIN_NAME:-ChargeSpot Admin}"
fi

# ---------------------------------------------------------------- services
step "Configuring the API service and daily backups"
cp "$HERE/server/chargespot-api.service" "$HERE/server/chargespot-backup.service" "$HERE/server/chargespot-backup.timer" /etc/systemd/system/
install -d -o postgres -g postgres -m 700 /var/backups/chargespot
systemctl daemon-reload
systemctl enable chargespot-backup.timer >/dev/null 2>&1
systemctl restart chargespot-backup.timer
systemctl enable chargespot-api >/dev/null 2>&1

step "Configuring SELinux"
if selinuxenabled 2>/dev/null; then
  semanage fcontext -a -t httpd_sys_content_t "$APP/www(/.*)?" 2>/dev/null || semanage fcontext -m -t httpd_sys_content_t "$APP/www(/.*)?"
  semanage fcontext -a -t bin_t "$APP/bin(/.*)?" 2>/dev/null || semanage fcontext -m -t bin_t "$APP/bin(/.*)?"
  restorecon -R "$APP"
  setsebool -P httpd_can_network_connect 1 # lets nginx reach the API on 127.0.0.1:4000
fi

systemctl restart chargespot-api
for i in $(seq 1 30); do
  curl -fsS http://127.0.0.1:4000/healthz >/dev/null 2>&1 && break
  sleep 1
  [[ $i == 30 ]] && { journalctl -u chargespot-api -n 40 --no-pager; die "the API did not start (log above)"; }
done

step "Configuring nginx"
if [[ ! -f /etc/nginx/nginx.conf.orig ]]; then cp /etc/nginx/nginx.conf /etc/nginx/nginx.conf.orig; fi
cp "$HERE/server/nginx.conf" /etc/nginx/nginx.conf
if [[ -f /etc/nginx/conf.d/chargespot.conf ]] && grep -q "managed by Certbot" /etc/nginx/conf.d/chargespot.conf \
   && grep -q "server_name $SERVER_NAME;" /etc/nginx/conf.d/chargespot.conf; then
  echo "Keeping the existing HTTPS site config (managed by certbot)."
else
  sed "s/__SERVER_NAME__/$SERVER_NAME/" "$HERE/server/chargespot.conf" >/etc/nginx/conf.d/chargespot.conf
fi
# Admin panel on its own domain: /admin/ on the website redirects there, and a second site serves it.
ADMIN_CONF=/etc/nginx/conf.d/chargespot-admin.conf
if [[ -n "$ADMIN_DOMAIN" ]]; then
  if grep -q "# BEGIN admin-path" /etc/nginx/conf.d/chargespot.conf; then
    sed -i "/# BEGIN admin-path/,/# END admin-path/c\\    # The admin panel has its own domain.\n    location ^~ /admin { return 301 $ADMIN_ORIGIN/; }" /etc/nginx/conf.d/chargespot.conf
  fi
  if [[ -f "$ADMIN_CONF" ]] && grep -q "managed by Certbot" "$ADMIN_CONF" && grep -q "server_name $ADMIN_DOMAIN;" "$ADMIN_CONF"; then
    echo "Keeping the existing HTTPS admin site config (managed by certbot)."
  else
    sed "s/__ADMIN_SERVER_NAME__/$ADMIN_DOMAIN/" "$HERE/server/chargespot-admin.conf" >"$ADMIN_CONF"
  fi
else
  rm -f "$ADMIN_CONF"
fi
nginx -t
systemctl enable nginx >/dev/null 2>&1
systemctl restart nginx

if systemctl is-active --quiet firewalld; then
  firewall-cmd --quiet --permanent --add-service=http --add-service=https
  firewall-cmd --quiet --reload
fi

if [[ -n "$DOMAIN" ]] && ! grep -q "managed by Certbot" /etc/nginx/conf.d/chargespot.conf; then
  step "Getting an HTTPS certificate for $DOMAIN"
  certbot --nginx -d "$DOMAIN" --non-interactive --agree-tos -m "$LE_EMAIL" --redirect
  systemctl enable --now certbot-renew.timer >/dev/null 2>&1 || true
fi
if [[ -n "$ADMIN_DOMAIN" ]] && ! grep -q "managed by Certbot" "$ADMIN_CONF"; then
  step "Getting an HTTPS certificate for $ADMIN_DOMAIN"
  certbot --nginx -d "$ADMIN_DOMAIN" --non-interactive --agree-tos -m "$LE_EMAIL" --redirect
  systemctl enable --now certbot-renew.timer >/dev/null 2>&1 || true
fi

step "Done: ChargeSpot $(cat "$APP/VERSION")"
echo "  Website:     $ORIGIN"
echo "  Admin panel: $ADMIN_ORIGIN"
echo "  Settings:    $ENV_FILE (then: sudo systemctl restart chargespot-api)"
echo "  Logs:        sudo journalctl -u chargespot-api -f"
if [[ -z "$DOMAIN" ]]; then
  warn "running on plain HTTP: passwords cross the internet unencrypted. Use this for testing only;"
  warn "point a domain at this server and re-run with --domain and --email to switch to HTTPS."
fi
