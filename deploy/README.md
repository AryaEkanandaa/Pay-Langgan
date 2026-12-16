# Deploy PayLanggan ke VPS

Panduan memasang PayLanggan di satu VPS Linux (Ubuntu 22.04/24.04 atau Debian 12).
Semua komponen berjalan di satu mesin dan hanya Caddy yang terbuka ke internet.

```
Internet ──HTTPS──> Caddy (:443, sertifikat otomatis)
                     ├─ /api/*, /public-assets/*  ──> API        127.0.0.1:8080  (paylanggan-api)
                     └─ selain itu                ──> frontend   /opt/paylanggan/current/web

Worker (paylanggan-worker) ──> renderer email 127.0.0.1:3101 (paylanggan-email) ──> SMTP
API + worker ──> PostgreSQL 127.0.0.1:5432 (lima akun RLS)     Logo ──> S3/R2
```

Frontend, API, dan script drop-in (`paylanggan.js`) memakai **satu domain**.
Script drop-in memanggil API di domain tempat script dimuat. Pakai subdomain
khusus, misalnya `app.domainmu.com`.

## Isi folder ini

| File | Fungsi |
| --- | --- |
| `build-release.ps1` | Dijalankan di Windows: membuat `release/paylanggan-<waktu>-<commit>.tar.gz` |
| `production.env.example` | Contoh konfigurasi produksi (menjadi `/etc/paylanggan/paylanggan.env`) |
| `server/setup.sh` | Persiapan server sekali: PostgreSQL, akun database, rahasia, Caddy, systemd, firewall |
| `server/deploy.sh` | Memasang release: cek konfigurasi, backup, migrasi, ganti versi, restart, cek kesehatan |
| `server/db-setup.sql` | Database dan enam akunnya (dipanggil `setup.sh`) |
| `server/backup.sh` | `pg_dump` harian (timer systemd) dan sebelum setiap migrasi |
| `server/Caddyfile` | HTTPS, header keamanan, cache, pembagian `/api` |
| `server/systemd/` | Unit `paylanggan-api`, `-worker`, `-email`, `-backup` |

## Yang perlu disiapkan dulu

- **VPS**: minimal 2 vCPU, 2 GB RAM, 20 GB disk, akses SSH dengan sudo.
- **Domain**: record DNS `A` (dan `AAAA` bila ada IPv6) dari subdomain ke IP VPS.
  Caddy baru bisa mengambil sertifikat setelah DNS mengarah ke server.
- **Xendit (live)**: secret key dan callback verification token dari dashboard Xendit.
  Ini akun PayLanggan sendiri untuk menagih langganan bisnis.
- **SMTP**: misalnya Brevo (sudah diuji; paket gratis sekitar 300 email per hari),
  Amazon SES, atau Mailgun. Verifikasi domain pengirim (`MAIL_FROM`) di penyedia
  SMTP dan pasang SPF, DKIM, dan DMARC, atau email akan masuk spam. Alamat Gmail
  sebagai pengirim bisa untuk uji, tapi tidak disarankan untuk produksi.
- **Penyimpanan logo S3**: misalnya Cloudflare R2. Buat bucket dengan akses publik
  (domain kustom atau `r2.dev`) dan access key dengan izin baca/tulis ke bucket itu.
- **Password manager**: untuk menyimpan `PAYMENT_CREDENTIAL_ENCRYPTION_KEY`.
  Kalau kunci ini hilang, semua kunci gateway bisnis dan autentikator Super Admin
  tidak bisa dibaca lagi.

## Langkah 1: buat release (di Windows)

Commit semua perubahan dulu, lalu dari folder proyek:

```powershell
powershell -ExecutionPolicy Bypass -File deploy\build-release.ps1 -Domain app.domainmu.com
```

Skrip ini mengompilasi binary Linux, membangun frontend dengan
`VITE_API_URL=https://app.domainmu.com`, membundel renderer email menjadi satu file,
lalu mengemas semuanya bersama `Migrations/` dan folder `deploy/`. Hasilnya ada di
`deploy\release\`. Untuk VPS ARM tambahkan `-Arch arm64`.

## Langkah 2: pasang Caddy dan Node.js (di server, sekali)

Ikuti petunjuk resmi. Saat panduan ini ditulis, perintahnya:

```bash
# Caddy (https://caddyserver.com/docs/install#debian-ubuntu-raspbian)
sudo apt install -y debian-keyring debian-archive-keyring apt-transport-https curl
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | sudo gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' | sudo tee /etc/apt/sources.list.d/caddy-stable.list
sudo apt update && sudo apt install -y caddy

# Node.js 22 (https://github.com/nodesource/distributions)
curl -fsSL https://deb.nodesource.com/setup_22.x | sudo -E bash -
sudo apt install -y nodejs
```

Renderer email butuh Node.js 20 atau lebih baru di `/usr/bin/node`. Node dari
repositori bawaan Ubuntu 22.04/24.04 terlalu lama.

## Langkah 3: siapkan server (sekali)

```bash
scp deploy/release/paylanggan-XXXX.tar.gz user@server:/tmp/
ssh user@server
cd /tmp && tar -xzf paylanggan-XXXX.tar.gz
sudo bash paylanggan-XXXX/deploy/server/setup.sh app.domainmu.com
```

`setup.sh` aman dijalankan ulang. Isinya:

- **User dan folder:** membuat user sistem `paylanggan` dan folder `/opt/paylanggan`,
  `/var/lib/paylanggan`, `/etc/paylanggan`, dan `/var/backups/paylanggan`.
- **PostgreSQL:** memasang PostgreSQL dan menaikkan `max_connections` ke 150.
- **Database:** membuat database `paylanggan` dengan enam akun:
  - `paylanggan_owner`: pemilik tabel, khusus untuk migrasi. Bukan superuser, tapi
    punya `BYPASSRLS` karena sebagian besar tabel memakai `FORCE ROW LEVEL SECURITY`.
  - Lima akun runtime RLS: `NOINHERIT`, `NOBYPASSRLS`, masing-masing anggota tepat
    satu role `paylanggan_*`.
- **File env:** menulis `/etc/paylanggan/paylanggan.env` (mode 640) dengan
  `JWT_SECRET`, `PAYMENT_CREDENTIAL_ENCRYPTION_KEY`, dan semua password database
  dibuat acak. Nilai yang sudah terisi tidak diganti.
- **Caddy dan systemd:** memasang Caddyfile dan unit systemd, lalu mengaktifkannya.
  Layanan belum dinyalakan.
- **Firewall:** hanya membuka port SSH, 80, dan 443 lewat `ufw`. Port SSH dibaca
  dari `sshd -T`, jadi port selain 22 ikut dibuka. API (8080), renderer (3101), dan
  PostgreSQL hanya bisa diakses dari mesin itu sendiri.

Skrip dijalankan dengan `bash` karena arsip yang dibuat di Windows tidak membawa
izin eksekusi. `deploy.sh` merapikan izin berkas release setelah dibongkar.

## Langkah 4: isi konfigurasi

```bash
sudo nano /etc/paylanggan/paylanggan.env
```

Isi nilai bertanda `[isi]`:

- **Xendit:** `XENDIT_SECRET_KEY` dan `XENDIT_CALLBACK_TOKEN` (live).
- **SMTP:** `SMTP_HOST`, `SMTP_USERNAME`, `SMTP_PASSWORD`, dan `MAIL_FROM`.
  Untuk Brevo: `SMTP_HOST=smtp-relay.brevo.com`, port 587, `SMTP_USERNAME` = login
  SMTP (`…@smtp-brevo.com`) dan `SMTP_PASSWORD` = SMTP key, keduanya dari
  *SMTP & API* di dashboard Brevo. `MAIL_FROM` harus pengirim yang sudah
  diverifikasi di Brevo. `SES_SNS_TOPIC_ARN` dibiarkan kosong.
  Agar alamat yang memantul otomatis diblokir, isi `BREVO_WEBHOOK_TOKEN` dengan
  teks acak yang panjang, lalu buat webhook transactional di Brevo ke
  `https://app.domainmu.com/api/v1/webhooks/email/brevo` (hard bounce, invalid
  email, spam) dengan token yang sama sebagai bearer token.
- **S3/R2:** `S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`,
  dan `PUBLIC_ASSET_URL`.

Simpan juga `PAYMENT_CREDENTIAL_ENCRYPTION_KEY` ke password manager sekarang.

Putuskan juga **`AUTOPAY_ENABLED`**. Nilai bawaannya `false`: debit kartu otomatis
ke pelanggan bisnis (trial dengan kartu, perpanjangan otomatis) tidak membuat tagihan
baru. Nyalakan hanya setelah alur itu diuji di sandbox.

## Langkah 5: pasang release

```bash
sudo bash /tmp/paylanggan-XXXX/deploy/server/deploy.sh /tmp/paylanggan-XXXX.tar.gz
```

Urutannya:

1. Membongkar release ke `/opt/paylanggan/releases/<versi>`.
2. Menjalankan `api -check-config`. Deploy berhenti bila API atau worker akan menolak
   konfigurasinya, misalnya karena mock masih aktif, ada rahasia yang kosong, atau S3
   belum diisi.
3. Mem-backup database ke `/var/backups/paylanggan`.
4. Menjalankan migrasi dengan `bin/migrate`.
5. Memindahkan `/opt/paylanggan/current` ke versi baru dan me-restart layanan.
6. Menunggu `/health/ready`. Kalau API tidak siap dalam 60 detik, versi sebelumnya
   dinyalakan lagi.

Setelah itu buka `https://app.domainmu.com`.

## Langkah 6: buat Super Admin

Password tidak diketik di command line supaya tidak tersimpan di riwayat shell:

```bash
read -rsp 'Password Super Admin: ' PW; echo
sudo -u paylanggan env PAYLANGGAN_ENV_FILE=/etc/paylanggan/paylanggan.env \
  /opt/paylanggan/current/bin/create-super-admin -name "Nama Anda" -email anda@domainmu.com -password "$PW"
unset PW
```

Pindai kode QR/secret TOTP yang ditampilkan dengan aplikasi autentikator. Kalau
perangkat hilang, daftarkan autentikator baru dengan `-enroll-totp -email ...`.

## Langkah 7: webhook Xendit

Daftarkan URL berikut di dashboard Xendit (live), lalu pakai tombol test di sana:

- `https://app.domainmu.com/api/v1/webhooks/xendit/platform-payment-sessions`
  (pembayaran langganan PayLanggan)
- `https://app.domainmu.com/api/v1/webhooks/xendit/payment-sessions`

Webhook gateway milik bisnis (`/api/v1/webhooks/business-gateways/<id>`) ditampilkan
di halaman Pengaturan pembayaran tiap bisnis.

## Sehari-hari

```bash
# Status dan log
systemctl status paylanggan-api paylanggan-worker paylanggan-email
journalctl -u paylanggan-api -f
journalctl -u paylanggan-worker --since "1 hour ago"
curl -s http://127.0.0.1:8080/health/ready

# Migrasi: status saja
sudo -u paylanggan env PAYLANGGAN_ENV_FILE=/etc/paylanggan/paylanggan.env \
  /opt/paylanggan/current/bin/migrate -dir /opt/paylanggan/current/Migrations status

# Backup manual dan daftar backup
sudo systemctl start paylanggan-backup && ls -lh /var/backups/paylanggan
```

**Rilis berikutnya:** ulangi langkah 1 dan 5. Release lama disimpan (5 terakhir).
Untuk kembali ke versi sebelumnya, jalankan `deploy.sh` dengan arsip versi itu.
Migrasi tidak bisa dibatalkan otomatis. Bila perlu, pulihkan backup yang dibuat
`deploy.sh` sebelum migrasi:

```bash
sudo systemctl stop paylanggan-worker paylanggan-api
sudo -u postgres pg_restore --clean --if-exists --no-owner --role=paylanggan_owner \
  -d paylanggan /var/backups/paylanggan/paylanggan_<waktu>.dump
```

**Migrasi ke database yang sudah berisi data:** migrasi baru sebaiknya dicoba dulu
pada salinan backup produksi di lokal. Ini penting untuk migrasi yang mengubah data
atau mengunci tabel besar. Di pengembangan, migrasi seperti itu punya runner di
`Backend/.tmp/<nama>-migration` dengan mode cek.

## Setelah live

- [ ] **Backup di luar server.** Salin `/var/backups/paylanggan` ke tempat lain secara
      berkala, misalnya bucket R2 terpisah lewat `rclone` di cron. Backup yang hanya
      ada di disk VPS ikut hilang kalau VPS hilang.
- [ ] **Uptime monitor.** Pasang pemantau dari luar ke `https://app.domainmu.com/`.
- [ ] **Uji alur nyata.** Coba satu pembayaran langganan platform dengan nominal kecil
      dan satu checkout pelanggan, lalu pastikan keduanya lunas lewat webhook dan
      email terkirim.
- [ ] **Pembaruan keamanan.** Aktifkan pembaruan otomatis: `sudo apt install unattended-upgrades`.
- [ ] **Akses SSH.** Gunakan kunci SSH dan matikan login SSH dengan password.
