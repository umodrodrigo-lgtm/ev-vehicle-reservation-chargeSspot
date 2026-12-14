#!/usr/bin/env bash
# Daily database backup (run by chargespot-backup.timer as the postgres user).
# Keeps the last 14 dumps in /var/backups/chargespot. Restore with:
#   sudo -u postgres pg_restore --clean --if-exists -d chargespot /var/backups/chargespot/<file>.dump
set -euo pipefail
dir=/var/backups/chargespot
mkdir -p "$dir"
file="$dir/chargespot-$(date +%Y%m%d-%H%M%S).dump"
/usr/pgsql-16/bin/pg_dump -Fc -d chargespot -f "$file"
ls -1t "$dir"/chargespot-*.dump | tail -n +15 | xargs -r rm -f
echo "backup written: $file"
