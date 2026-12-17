#!/usr/bin/env bash
# Builds ChargeSpot from this git checkout on the server itself, then installs it.
# For a Rocky Linux 8/9 server that cloned the repository from GitHub.
#
#   git clone https://github.com/<user>/<repo>.git chargespot-src
#   cd chargespot-src
#   sudo bash deploy/install-from-git.sh --domain ev.example.com --email you@example.com
#   (add --admin-domain admin.ev.example.com to serve the admin panel on its own domain)
#
# Updating later:
#   cd chargespot-src && git pull && sudo bash deploy/install-from-git.sh --domain ... --email ...
#
# All options are passed on to install.sh (see: deploy/server/install.sh --help).
# The first run downloads Go and Node.js into /opt/chargespot-tools (only used for building).
set -euo pipefail

TOOLS=/opt/chargespot-tools
NODE_MAJOR=22
REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
STAGE=/tmp/chargespot-build

step() { printf '\n\033[1;32m==> %s\033[0m\n' "$*"; }
die() { printf '\033[1;31mERROR: %s\033[0m\n' "$*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "run with sudo"
[[ -f "$REPO/backend/go.mod" && -f "$REPO/package.json" ]] || die "run this from inside the cloned repository"

case "$(uname -m)" in
  x86_64) ARCH=amd64; NODE_ARCH=x64 ;;
  aarch64) ARCH=arm64; NODE_ARCH=arm64 ;;
  *) die "unsupported CPU $(uname -m)" ;;
esac

# Files in the checkout belong to the user who cloned it; build as that user so
# node_modules and dist/ don't end up owned by root.
BUILD_USER="${SUDO_USER:-root}"
as_builder() { if [[ "$BUILD_USER" == root ]]; then env "$@"; else sudo -u "$BUILD_USER" env "$@"; fi; }

step "Installing build tools (git, tar)"
dnf -y -q install git tar xz curl >/dev/null

# ---------------------------------------------------------------- swap
# Building the web apps needs about 2 GB of memory; small instances get a swap file.
mem_mb=$(awk '/MemTotal/ {print int($2/1024)}' /proc/meminfo)
swap_mb=$(awk '/SwapTotal/ {print int($2/1024)}' /proc/meminfo)
if (( mem_mb + swap_mb < 3000 )) && [[ ! -f /swapfile ]]; then
  step "Adding a 2 GB swap file (server has ${mem_mb} MB memory)"
  dd if=/dev/zero of=/swapfile bs=1M count=2048 status=none
  chmod 600 /swapfile
  mkswap /swapfile >/dev/null
  swapon /swapfile
  grep -q '^/swapfile' /etc/fstab || echo '/swapfile none swap sw 0 0' >> /etc/fstab
fi

# ---------------------------------------------------------------- Go
need_go=$(awk '/^go / {print $2; exit}' "$REPO/backend/go.mod")
have_go=$("$TOOLS/go/bin/go" env GOVERSION 2>/dev/null | sed 's/^go//' || true)
if [[ -z "$have_go" ]] || [[ "$(printf '%s\n%s\n' "$need_go" "$have_go" | sort -V | head -1)" != "$need_go" ]]; then
  latest=$(curl -fsSL 'https://go.dev/VERSION?m=text' | head -1)
  step "Installing $latest (project needs go $need_go)"
  mkdir -p "$TOOLS"
  rm -rf "$TOOLS/go"
  curl -fsSL "https://go.dev/dl/${latest}.linux-${ARCH}.tar.gz" | tar -xz -C "$TOOLS"
fi

# ---------------------------------------------------------------- Node.js
if ! "$TOOLS/node/bin/node" -v 2>/dev/null | grep -q "^v${NODE_MAJOR}\."; then
  base="https://nodejs.org/dist/latest-v${NODE_MAJOR}.x"
  file=$(curl -fsSL "$base/SHASUMS256.txt" | awk -v a="linux-${NODE_ARCH}.tar.xz" '$2 ~ a"$" {print $2; exit}')
  [[ -n "$file" ]] || die "could not find a Node.js ${NODE_MAJOR} download"
  step "Installing Node.js ${file%.tar.xz}"
  mkdir -p "$TOOLS"
  rm -rf "$TOOLS/node"
  mkdir "$TOOLS/node"
  curl -fsSL "$base/$file" | tar -xJ -C "$TOOLS/node" --strip-components=1
fi

BUILD_PATH="$TOOLS/go/bin:$TOOLS/node/bin:/usr/local/bin:/usr/bin:/bin"
GOCACHE_DIR="$TOOLS/cache"
mkdir -p "$GOCACHE_DIR"


# ---------------------------------------------------------------- build
# The admin panel is built for where it will be served: its own domain (--admin-domain) or /admin/.
ADMIN_BASE=/admin/
for arg in "$@"; do [[ "$arg" == --admin-domain ]] && ADMIN_BASE=/; done

step "Building the website and admin panel (admin panel served at $ADMIN_BASE)"
cd "$REPO"
as_builder PATH="$BUILD_PATH" HOME="$(getent passwd "$BUILD_USER" | cut -d: -f6)" npm ci --no-audit --no-fund
as_builder PATH="$BUILD_PATH" HOME="$(getent passwd "$BUILD_USER" | cut -d: -f6)" ADMIN_BASE="$ADMIN_BASE" npm run build

rm -rf "$STAGE"
mkdir -p "$STAGE/bin" "$STAGE/www/admin" "$STAGE/migrations" "$STAGE/server"
[[ "$BUILD_USER" == root ]] || chown -R "$BUILD_USER" "$STAGE" "$GOCACHE_DIR"
cp -r web/dist/. "$STAGE/www/"
cp -r admin/dist/. "$STAGE/www/admin/"

step "Building the API and seed tool"
for cmd in api seed; do
  (cd backend && as_builder PATH="$BUILD_PATH" HOME="$(getent passwd "$BUILD_USER" | cut -d: -f6)" \
    GOCACHE="$GOCACHE_DIR/go-build" GOMODCACHE="$GOCACHE_DIR/mod" GOTOOLCHAIN=local CGO_ENABLED=0 \
    go build -trimpath -ldflags '-s -w' -o "$STAGE/bin/chargespot-$cmd" "./cmd/$cmd")
done

cp backend/db/migrations/*.sql "$STAGE/migrations/"
for f in deploy/server/*; do
  name=$(basename "$f")
  target="$STAGE/server/$name"
  [[ "$name" == install.sh ]] && target="$STAGE/install.sh"
  sed 's/\r$//' "$f" > "$target"   # make sure of Linux line endings
done
echo "$ARCH" > "$STAGE/ARCH"
commit=$(git -c safe.directory="$REPO" -C "$REPO" rev-parse --short HEAD 2>/dev/null || echo unknown)
branch=$(git -c safe.directory="$REPO" -C "$REPO" rev-parse --abbrev-ref HEAD 2>/dev/null || echo unknown)
echo "$(date +%Y.%m.%d-%H%M) ($branch@$commit)" > "$STAGE/VERSION"

# ---------------------------------------------------------------- install
step "Running the installer"
bash "$STAGE/install.sh" "$@"
rm -rf "$STAGE"
