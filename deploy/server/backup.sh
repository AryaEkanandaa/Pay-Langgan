#!/usr/bin/env bash
# Daily database backup, run as the postgres user by paylanggan-backup.timer
# (and by deploy.sh before every migration). Keeps 14 days in
# /var/backups/paylanggan. Copy these files off the server too (see README):
# a backup on the same disk does not survive losing the VPS.
set -euo pipefail

DB_NAME="${1:-paylanggan}"
DIR=/var/backups/paylanggan
KEEP_DAYS=14

umask 077
mkdir -p "$DIR"
file="$DIR/${DB_NAME}_$(date -u +%Y-%m-%dT%H%M%SZ).dump"
pg_dump --format=custom --no-owner --file="$file.partial" "$DB_NAME"
mv "$file.partial" "$file"
find "$DIR" -name "${DB_NAME}_*.dump" -type f -mtime +"$KEEP_DAYS" -delete
echo "Backup: $file ($(du -h "$file" | cut -f1))"
