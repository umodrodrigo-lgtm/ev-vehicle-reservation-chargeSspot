# Deploy ChargeSpot to AWS (Rocky Linux)

Everything runs on one EC2 server:

```
Internet ──► nginx :80/:443 ──┬─ /          website + client app   (/opt/chargespot/www)
                              ├─ /admin/    admin panel            (/opt/chargespot/www/admin)
                              ├─ /api/      ─┐
                              └─ /ws        ─┴► ChargeSpot API on 127.0.0.1:4000 (systemd: chargespot-api)
                                                    │
                                                    └► PostgreSQL 16 + PostGIS (local only)
```

With `--admin-domain admin.ev.example.com`, the admin panel gets its own host name instead of `/admin/`
(a second nginx site with its own certificate; `/admin` on the website then redirects there).

You build the release on your Windows PC; the server only needs the uploaded package.
`install.sh` does the server setup: packages, database, secrets, HTTPS, firewall, SELinux and daily backups.

## 1. Create the server (AWS console)

1. **EC2 → Launch instance**
   - **AMI**: search the AWS Marketplace for **Rocky Linux 9** (the official image, free). Rocky 8 also works.
   - **Instance type**: `t3.small` (2 GB RAM) or larger. For an ARM `t4g.small`, build with `-Arch arm64` in step 3.
   - **Key pair**: create one and download the `.pem` file.
   - **Storage**: 20 GB gp3.
   - **Security group**: allow
     - SSH (22) from **My IP** only
     - HTTP (80) from anywhere
     - HTTPS (443) from anywhere

     Don't open 4000 or 5432.
2. **EC2 → Elastic IPs → Allocate**, then **Associate** it with the instance, so the address never changes.
3. **Domain (recommended)**: at your DNS provider, add an **A record**, e.g. `ev.example.com`, pointing to the
   Elastic IP. HTTPS needs a domain. Without one the site runs on plain HTTP, which is fine for testing only.

## 2. Connect

Windows 10/11 has `ssh` and `scp` built in. Rocky's user name is **rocky**.

```
ssh -i C:\keys\chargespot.pem rocky@<ELASTIC-IP>
```

If Windows says *UNPROTECTED PRIVATE KEY FILE*, run this once in PowerShell and try again:

```
icacls C:\keys\chargespot.pem /inheritance:r /grant:r "$($env:USERNAME):(R)"
```

## Install from GitHub (git clone): the easy way

The server downloads the code and builds it itself, so steps 3 and 4 below are not needed.
On the server:

```
sudo dnf -y install git
git clone https://github.com/umodrodrigo-lgtm/ev-vehicle-reservation-chargeSspot.git chargespot-src
cd chargespot-src
sudo bash deploy/install-from-git.sh --domain ev.example.com --email you@example.com
```

- To install a particular branch, add `-b web-server-branch` to `git clone`, or run `git checkout web-server-branch`
  before the install.
- Without a domain, leave out `--domain` and `--email`. The site then runs on plain HTTP, for testing only.
- **Admin panel on its own domain:** add `--admin-domain admin.ev.example.com` (its DNS A record must point at
  this server too). The admin panel is then built and served at `https://admin.ev.example.com`. Keep using
  the option on every update; without it, the admin panel goes back to `/admin/`.
- The first run downloads Go and Node.js into `/opt/chargespot-tools` (used only for building) and takes
  about 5–10 minutes. On a 2 GB server it also adds a 2 GB swap file so the build doesn't run out of memory.
- If the repository is **private**, `git clone` asks for a user name and password. Use your GitHub user name,
  and a [personal access token](https://github.com/settings/tokens) (read access to the repository) as the password.

**Updating later:** push your changes to GitHub from your PC, then on the server:

```
cd ~/chargespot-src
git pull
sudo bash deploy/install-from-git.sh --domain ev.example.com --email you@example.com
```

Your data, settings and certificate are kept. Then continue with [step 5](#5-add-your-stations-and-clients-jmeter).

## 3. Build the release (on your PC)

From the project folder:

```
powershell -ExecutionPolicy Bypass -File deploy\build-release.ps1
```

This writes `deploy\dist\chargespot-release.tar.gz`, which contains:
- the built website and admin panel
- the Linux API and seed tool
- the database migrations
- the server files

For a Graviton (`t4g`) server, add `-Arch arm64`.

## 4. Upload and install

```
scp -i C:\keys\chargespot.pem deploy\dist\chargespot-release.tar.gz rocky@<ELASTIC-IP>:~
ssh -i C:\keys\chargespot.pem rocky@<ELASTIC-IP>
```

On the server:

```
rm -rf chargespot && tar -xzf chargespot-release.tar.gz
sudo bash chargespot/install.sh --domain ev.example.com --email you@example.com
```

Without a domain (HTTP, testing only): `sudo bash chargespot/install.sh`

For the admin panel on its own domain, build with `deploy\build-release.ps1 -AdminDomain` and add
`--admin-domain admin.ev.example.com` to `install.sh`.

The first install takes a few minutes. It:
1. Installs PostgreSQL 16 + PostGIS, nginx and certbot.
2. Creates the database and random secrets in `/etc/chargespot/api.env`.
3. Loads the plug types and the vehicle catalog.
4. **Asks for the first admin account** (email, name, password).
5. Starts everything and, with `--domain`, gets a free Let's Encrypt certificate.

The demo accounts from the local setup are **not** created on the server. To also load the fictional sample
stations, add `--sample-stations` to the first install.

When it finishes:

- Website: `https://ev.example.com`
- Admin panel: `https://ev.example.com/admin` (or `https://admin.ev.example.com` with `--admin-domain`)

## 5. Add your stations and clients (JMeter)

On your PC, run the import plan from `tools/jmeter` against the server. It asks for the server's admin email and password:

```
cd tools\jmeter
run-import.bat ev.example.com
```

The API allows 10 sign-ups per minute per computer, so the plan registers 9 clients a minute. For a faster
one-off import:
1. On the server, set `AUTH_RATE_PER_MINUTE=600` in `/etc/chargespot/api.env` and run
   `sudo systemctl restart chargespot-api`.
2. Run `run-import.bat ev.example.com fast`.
3. Set the limit back to `10` and restart the API.

## Updating to a new version

Build and upload as in steps 3 and 4, then on the server:

```
rm -rf chargespot && tar -xzf chargespot-release.tar.gz
sudo bash chargespot/install.sh --domain ev.example.com --email you@example.com
```

The script replaces the app, applies new database migrations and restarts the services. Your data, your
settings and your HTTPS certificate are kept. Use the same options as the first time.

## Everyday commands (on the server)

| Task | Command |
| --- | --- |
| API status / restart | `sudo systemctl status chargespot-api` / `sudo systemctl restart chargespot-api` |
| API logs (live) | `sudo journalctl -u chargespot-api -f` |
| nginx logs | `sudo tail -f /var/log/nginx/access.log /var/log/nginx/error.log` |
| Change settings | `sudo nano /etc/chargespot/api.env`, then restart the API |
| Reset an admin password, or add another admin | `sudo bash -c 'export $(grep ^DATABASE_URL= /etc/chargespot/api.env); ADMIN_PASSWORD="New@Pass123" /opt/chargespot/bin/chargespot-seed -admin-email you@example.com -admin-name "Your Name"'` |
| Back up now | `sudo systemctl start chargespot-backup` (also runs daily at 02:30; the last 14 are kept in `/var/backups/chargespot`) |
| Restore a backup | `sudo systemctl stop chargespot-api && sudo -u postgres pg_restore --clean --if-exists -d chargespot /var/backups/chargespot/<file>.dump && sudo systemctl start chargespot-api` |
| Database console | `sudo -u postgres psql chargespot` |
| Installed version | `cat /opt/chargespot/VERSION` |

Copy backups off the server too, for example to S3 with `aws s3 cp`. A backup on the same disk won't survive
losing the server.

## Email

Booking emails need an SMTP server; until one is set up, emails are logged as "not sent" and in-app
notifications still work. With Amazon SES:
1. Verify your domain in SES.
2. Create SMTP credentials.
3. In `/etc/chargespot/api.env` set:

   ```
   SMTP_HOST=email-smtp.<region>.amazonaws.com
   SMTP_PORT=587
   SMTP_USERNAME=<SES SMTP user>
   SMTP_PASSWORD=<SES SMTP password>
   SMTP_FROM=ChargeSpot <no-reply@ev.example.com>
   ```
4. Restart the API.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| "502 Bad Gateway" | The API isn't running: `sudo journalctl -u chargespot-api -n 50` |
| certbot fails | The domain's A record must point to the Elastic IP, and port 80 must be open in the security group. Check with `dig +short ev.example.com`, then re-run `install.sh` |
| Signed out after every page reload on plain HTTP | `COOKIE_SECURE` must be `false` without HTTPS. `install.sh` sets it; check `/etc/chargespot/api.env` |
| Live updates don't arrive | `CORS_ORIGINS` in `api.env` must be exactly the address in the browser, e.g. `https://ev.example.com` |
| Something blocked by SELinux | `sudo ausearch -m avc -ts recent` |
| Site unreachable | Security group allows 80/443; `sudo systemctl status nginx` |

## Security notes

- The database and API listen on the server only (127.0.0.1); just nginx faces the internet.
- Secrets are generated on the server and stored in `/etc/chargespot/api.env` (readable by root only).
- Turn on automatic security updates: `sudo dnf install -y dnf-automatic && sudo systemctl enable --now dnf-automatic-install.timer`.
- Keep SSH limited to your IP in the security group.
