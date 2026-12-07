#!/usr/bin/env bash
# Installs a PayLanggan release built by deploy/build-release.ps1. Run as root
# on the server after setup.sh:
#
#   sudo bash ./deploy.sh /path/to/paylanggan-<versi>.tar.gz
#
# Steps: unpack into /opt/paylanggan/releases/<versi>, check the configuration,
# back up the database, apply migrations, switch /opt/paylanggan/current to the
# new release, restart the services and wait for /health/ready. If the new
# API does not become ready, the previous release is started again (migrations
# are not undone: restore the backup printed above if one must be).
set -euo pipefail

ARCHIVE="${1:-}"
if [[ -z "$ARCHIVE" || ! -f "$ARCHIVE" ]]; then
  echo "Pemakaian: sudo $0 <paylanggan-versi.tar.gz>" >&2
  exit 2
fi
if [[ $EUID -ne 0 ]]; then
  echo "Jalankan sebagai root (sudo)." >&2
  exit 1
fi

BASE=/opt/paylanggan
ENV_FILE=/etc/paylanggan/paylanggan.env
NAME="$(basename "$ARCHIVE" .tar.gz)"
TARGET="$BASE/releases/$NAME"
KEEP=5

step() { echo; echo "==> $*"; }
as_app() { runuser -u paylanggan -- env PAYLANGGAN_ENV_FILE="$ENV_FILE" "$@"; }

[[ -f "$ENV_FILE" ]] || { echo "$ENV_FILE belum ada. Jalankan setup.sh dulu." >&2; exit 1; }
for key in XENDIT_SECRET_KEY XENDIT_CALLBACK_TOKEN SMTP_HOST MAIL_FROM S3_ENDPOINT S3_BUCKET S3_ACCESS_KEY_ID S3_SECRET_ACCESS_KEY PUBLIC_ASSET_URL; do
  if [[ -z "$(sed -n "s/^$key=//p" "$ENV_FILE" | tail -n 1)" ]]; then
    echo "$key di $ENV_FILE masih kosong." >&2
    exit 1
  fi
done

step "Membongkar $NAME"
if [[ -d "$TARGET" ]]; then
  echo "$TARGET sudah ada; dipakai ulang."
else
  tmp="$(mktemp -d "$BASE/releases/.unpack.XXXXXX")"
  tar -xzf "$ARCHIVE" -C "$tmp"
  inner="$(find "$tmp" -mindepth 1 -maxdepth 1 -type d | head -n 1)"
  [[ -x "$inner/bin/api" || -f "$inner/bin/api" ]] || { echo "Arsip tidak berisi bin/api." >&2; rm -rf "$tmp"; exit 1; }
  mv "$inner" "$TARGET"
  rm -rf "$tmp"
fi
# Archives built on Windows carry no Unix modes (files 666, folders 777):
# make the release writable only by root, and the programs executable.
chown -R root:root "$TARGET"
chmod -R u=rwX,go=rX "$TARGET"
chmod 755 "$TARGET"/bin/* "$TARGET"/deploy/server/*.sh
cat "$TARGET/VERSION" 2>/dev/null || true

step "Memeriksa konfigurasi produksi"
# The API refuses to start with an invalid production configuration; check it
# before touching the database or the running services.
as_app "$TARGET/bin/api" -check-config

step "Backup database"
DB_NAME="$(sed -n 's/^DB_NAME=//p' "$ENV_FILE" | tail -n 1)"
runuser -u postgres -- "$TARGET/deploy/server/backup.sh" "$DB_NAME"

step "Migrasi database"
as_app "$TARGET/bin/migrate" -dir "$TARGET/Migrations" status
as_app "$TARGET/bin/migrate" -dir "$TARGET/Migrations" up

step "Mengaktifkan release"
PREVIOUS="$(readlink -f "$BASE/current" 2>/dev/null || true)"
ln -sfn "$TARGET" "$BASE/current.new"
mv -Tf "$BASE/current.new" "$BASE/current"
systemctl restart paylanggan-email paylanggan-api paylanggan-worker
systemctl reload caddy 2>/dev/null || systemctl restart caddy
# setup.sh only enables the timer; its script exists from the first release on.
systemctl start paylanggan-backup.timer

step "Menunggu API siap"
ready=false
for _ in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:8080/health/ready >/dev/null 2>&1; then ready=true; break; fi
  sleep 2
done
if ! $ready; then
  echo "API tidak siap dalam 60 detik. Log terakhir:" >&2
  journalctl -u paylanggan-api -n 30 --no-pager >&2 || true
  if [[ -n "$PREVIOUS" && -d "$PREVIOUS" && "$PREVIOUS" != "$TARGET" ]]; then
    echo "Kembali ke $(basename "$PREVIOUS")." >&2
    ln -sfn "$PREVIOUS" "$BASE/current.new"
    mv -Tf "$BASE/current.new" "$BASE/current"
    systemctl restart paylanggan-email paylanggan-api paylanggan-worker
  fi
  exit 1
fi
systemctl --no-pager --lines=0 status paylanggan-api paylanggan-worker paylanggan-email | grep -E '●|Active:'

step "Merapikan release lama (simpan $KEEP terakhir)"
current="$(readlink -f "$BASE/current")"
ls -1dt "$BASE"/releases/*/ 2>/dev/null | sed 's:/$::' | tail -n +$((KEEP + 1)) | while read -r old; do
  [[ "$old" == "$current" ]] || rm -rf "$old"
done

echo
echo "Release $NAME aktif."
