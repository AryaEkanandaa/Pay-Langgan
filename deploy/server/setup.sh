#!/usr/bin/env bash
# One-time server preparation for PayLanggan on Ubuntu 22.04/24.04 (or Debian
# 12). Run as root from an unpacked release, after installing Caddy and
# Node.js 20+ (see deploy/README.md):
#
#   sudo bash ./deploy/server/setup.sh paylanggan.domainmu.com
#
# It creates the paylanggan system user and folders, installs PostgreSQL,
# creates the database and its six accounts, writes
# /etc/paylanggan/paylanggan.env with generated secrets (existing values are
# kept), installs the Caddyfile and systemd units, and opens only SSH, HTTP
# and HTTPS in the firewall. Running it again is safe. It does not start
# PayLanggan: fill in the [isi] values, then run deploy.sh.
set -euo pipefail

DOMAIN="${1:-}"
if [[ -z "$DOMAIN" || ! "$DOMAIN" =~ ^[A-Za-z0-9.-]+\.[A-Za-z]{2,}$ ]]; then
  echo "Pemakaian: sudo $0 <domain>   (contoh: paylanggan.domainmu.com)" >&2
  exit 2
fi
if [[ $EUID -ne 0 ]]; then
  echo "Jalankan sebagai root (sudo)." >&2
  exit 1
fi

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENV_FILE=/etc/paylanggan/paylanggan.env

step() { echo; echo "==> $*"; }

step "Memeriksa Caddy dan Node.js"
if ! command -v caddy >/dev/null; then
  echo "Caddy belum terpasang. Pasang dulu (lihat deploy/README.md, langkah 2)." >&2
  exit 1
fi
if ! command -v node >/dev/null || [[ "$(node -p 'process.versions.node.split(".")[0]')" -lt 20 ]]; then
  echo "Node.js 20 atau lebih baru belum terpasang (lihat deploy/README.md, langkah 2)." >&2
  exit 1
fi
if [[ "$(command -v node)" != /usr/bin/node ]]; then
  echo "paylanggan-email.service menjalankan /usr/bin/node, tetapi node ada di $(command -v node)." >&2
  echo "Sesuaikan ExecStart di $HERE/systemd/paylanggan-email.service atau pasang Node lewat NodeSource." >&2
  exit 1
fi

step "Memasang PostgreSQL dan ufw"
apt-get update -q
DEBIAN_FRONTEND=noninteractive apt-get install -y -q postgresql postgresql-client ufw openssl
systemctl enable --now postgresql >/dev/null

step "Membuat user dan folder"
id paylanggan >/dev/null 2>&1 || useradd --system --home-dir /var/lib/paylanggan --shell /usr/sbin/nologin paylanggan
install -d -m 755 /opt/paylanggan /opt/paylanggan/releases
install -d -m 750 -o paylanggan -g paylanggan /var/lib/paylanggan
install -d -m 750 -o root -g paylanggan /etc/paylanggan
install -d -m 700 -o postgres -g postgres /var/backups/paylanggan

step "Menyiapkan $ENV_FILE"
if [[ ! -f "$ENV_FILE" ]]; then
  sed "s/paylanggan\.example\.com/$DOMAIN/g" "$HERE/../production.env.example" > "$ENV_FILE"
  echo "Dibuat dari production.env.example."
else
  echo "Sudah ada; nilai yang sudah terisi tidak diubah."
fi
chown root:paylanggan "$ENV_FILE"
chmod 640 "$ENV_FILE"

get_env() { sed -n "s/^$1=//p" "$ENV_FILE" | tail -n 1; }
# Fills KEY only when it is empty, so secrets are never replaced.
fill_env() {
  local key="$1" value="$2"
  if grep -q "^$key=" "$ENV_FILE"; then
    [[ -n "$(get_env "$key")" ]] && return 0
    sed -i "s|^$key=.*|$key=$value|" "$ENV_FILE"
  else
    echo "$key=$value" >> "$ENV_FILE"
  fi
}
fill_env JWT_SECRET "$(openssl rand -hex 32)"
fill_env PAYMENT_CREDENTIAL_ENCRYPTION_KEY "$(openssl rand -base64 32)"
for key in DB_PASSWORD RLS_TENANT_DB_PASSWORD RLS_IDENTITY_DB_PASSWORD RLS_RESOLVER_DB_PASSWORD RLS_WORKER_DB_PASSWORD RLS_PLATFORM_DB_PASSWORD; do
  fill_env "$key" "$(openssl rand -hex 24)"
done

step "Menyiapkan PostgreSQL"
pg() { runuser -u postgres -- env PGOPTIONS='-c client_min_messages=warning' psql -X -v ON_ERROR_STOP=1 "$@"; }
if [[ "$(pg -Atc 'SHOW max_connections')" -lt 150 ]]; then
  # Room for the API and worker pools (see the connection note in the env file).
  pg -qc 'ALTER SYSTEM SET max_connections = 150'
  systemctl restart postgresql
  echo "max_connections dinaikkan ke 150."
fi
echo "PostgreSQL listen_addresses: $(pg -Atc 'SHOW listen_addresses') (biarkan localhost)"
# The SQL file goes through stdin: the postgres user may not be able to read
# the release folder.
pg -q -d postgres \
  -v dbname="$(get_env DB_NAME)" \
  -v owner="$(get_env DB_USER)" -v owner_password="$(get_env DB_PASSWORD)" \
  -v tenant="$(get_env RLS_TENANT_DB_USER)" -v tenant_password="$(get_env RLS_TENANT_DB_PASSWORD)" \
  -v identity="$(get_env RLS_IDENTITY_DB_USER)" -v identity_password="$(get_env RLS_IDENTITY_DB_PASSWORD)" \
  -v resolver="$(get_env RLS_RESOLVER_DB_USER)" -v resolver_password="$(get_env RLS_RESOLVER_DB_PASSWORD)" \
  -v worker="$(get_env RLS_WORKER_DB_USER)" -v worker_password="$(get_env RLS_WORKER_DB_PASSWORD)" \
  -v platform="$(get_env RLS_PLATFORM_DB_USER)" -v platform_password="$(get_env RLS_PLATFORM_DB_PASSWORD)" \
  -f - < "$HERE/db-setup.sql"
echo "Database $(get_env DB_NAME) dan akun-akunnya siap."

step "Memasang Caddyfile dan unit systemd"
if [[ -f /etc/caddy/Caddyfile ]] && ! grep -q "PayLanggan behind Caddy" /etc/caddy/Caddyfile; then
  cp /etc/caddy/Caddyfile "/etc/caddy/Caddyfile.before-paylanggan"
  echo "Caddyfile lama disimpan sebagai /etc/caddy/Caddyfile.before-paylanggan"
fi
sed "s/paylanggan\.example\.com/$DOMAIN/g" "$HERE/Caddyfile" > /etc/caddy/Caddyfile
caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile >/dev/null
install -m 644 "$HERE"/systemd/paylanggan-*.service "$HERE"/systemd/paylanggan-*.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable paylanggan-api paylanggan-worker paylanggan-email paylanggan-backup.timer >/dev/null

step "Firewall: hanya SSH, HTTP, HTTPS"
# Open the port(s) sshd actually listens on, not just 22: enabling ufw without
# them locks you out of the server.
# sshd -T needs /run/sshd, which is missing while Ubuntu 24.04's ssh.socket
# has not started sshd yet.
[[ -d /run/sshd ]] || install -d -m 755 /run/sshd
ssh_ports="$(sshd -T 2>/dev/null | awk '$1 == "port" { print $2 }' | sort -u)"
if [[ -z "$ssh_ports" ]]; then
  echo "Port SSH tidak bisa dibaca dari 'sshd -T'; firewall TIDAK diaktifkan." >&2
  echo "Aktifkan sendiri: sudo ufw allow <port-ssh>/tcp && sudo ufw allow 80/tcp && sudo ufw allow 443/tcp && sudo ufw enable" >&2
  exit 1
fi
for port in $ssh_ports; do
  ufw allow "$port/tcp" comment 'SSH' >/dev/null
done
ufw allow 80/tcp >/dev/null
ufw allow 443/tcp >/dev/null
ufw --force enable >/dev/null
ufw status | sed -n '1,12p'

cat <<EOF

Selesai. Langkah berikutnya:
  1. Isi nilai [isi] di $ENV_FILE (Xendit, SMTP, S3/R2):
       sudo nano $ENV_FILE
     Simpan salinan PAYMENT_CREDENTIAL_ENCRYPTION_KEY di password manager.
  2. Pasang release: sudo bash $HERE/deploy.sh <file release .tar.gz>
EOF
