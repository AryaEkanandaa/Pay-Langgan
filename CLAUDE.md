# PayLanggan

Platform langganan dan penagihan (SaaS) untuk bisnis di Indonesia. Backend Go di `Backend/`,
frontend React di `Frontend/`, migrasi SQL di `Migrations/`. Bahasa antarmuka: Indonesia.

## Git

- Jangan commit atau push kecuali diminta.
- Jangan tambahkan baris `Co-Authored-By` di pesan commit.
- Jangan tambahkan keterangan "Generated with Claude Code" di deskripsi pull request.
- Jangan commit file rahasia (`.env`, kredensial). Jangan pernah menampilkan atau menyalin isi `.env`.

## Backend (Go + Echo + sqlx + PostgreSQL)

- Isolasi multi-tenant pakai RLS. Setiap request bisnis berjalan di pool koneksi per bisnis
  (`cmd/api/scope_router.go`, `internal/database/db.go` `NewTenant`). Pool tenant terikat ke satu
  bisnis lewat opsi `role=paylanggan_tenant` dan `app.business_id`.
- Role database terpisah: tenant, identity, resolver, worker, platform. Resolver hanya memetakan ID
  publik ke bisnis dan hanya punya grant per kolom.
- Endpoint publik di bawah `/api/v1/embed/sites/:site/...`, `/portal/...`, `/checkout/...` sudah
  otomatis diarahkan ke pool tenant yang benar oleh scope router.
- Query bisnis tetap filter `business_id` walau sudah ada RLS.
- Peran pengguna: admin, sales, finance (plus super_admin untuk platform). Batasi endpoint dengan
  middleware peran yang dipakai di `internal/routes/*.go`. Data uang disembunyikan untuk sales.
- Audit log: repository menerima `entries ...models.AuditLog` dan menulis lewat `audit.Run`
  (satu transaksi). Di dalam transaksi yang sudah ada pakai `audit.Record`. Service menerima
  `actorID` sebagai parameter terakhir. Aksi baru wajib didaftarkan di `internal/services/audit/service.go`
  (`Actions`) dan di `Frontend/src/lib/activityLabels.ts`.
- `Exec` yang berisi beberapa statement tidak boleh memakai argumen (`pq` menolaknya); pecah jadi beberapa `Exec`.
- Banyak tabel lama memakai `TIMESTAMP` berisi waktu UTC (`NOW() AT TIME ZONE 'UTC'`); tabel/kolom
  baru sebaiknya `TIMESTAMPTZ`. Perhatikan saat membandingkan keduanya.
- ID memakai UUID: jangan mengurutkan "terbaru" berdasarkan `id`, pakai `created_at DESC, id DESC`.

## Migrasi

- Nama file: `Migrations/YYYY-MM-DD-NN_nama.sql` dengan penanda `-- +goose Up` / `-- +goose Down`.
  goose tidak bisa membaca nama file ini.
- Nomor terakhir 82, jadi migrasi baru mulai dari 83.
- Database lokal dibangun ulang dengan `reset-database.bat` (`Backend/scripts/reset-database.ps1`).
- Untuk database yang sudah berisi data, buat runner di `Backend/.tmp/<nama>-migration/main.go`
  dengan mode cek (tanpa argumen) dan `apply`, seperti `Backend/.tmp/embed-install-migration/main.go`.
  Jalankan dari folder `Backend`.
- Tabel baru wajib punya RLS policy dan GRANT ke role `paylanggan_tenant`, `paylanggan_worker`,
  `paylanggan_platform`. Ikuti pola migrasi 51–54.
- Semua ID memakai UUID.

## Frontend (React 19 + Vite + Tailwind v4)

- Pakai komponen yang ada: `ui/Modal`, `ui/ConfirmDialog` (tone `danger` | `primary`,
  `confirmDisabled`), `hooks/useConfirmAction`, `ui/StatusStamp` (tone paid/waiting/void/info/muted),
  `ui/Select`, `ui/Input`, `ui/SearchPicker`, `ui/buttonStyles`, `ui/GlassPanel`.
- Semua panggilan API lewat `src/lib/api.ts` (tambah fungsi dan tipe di sana).
- Logika murni ditaruh di `src/lib/*.ts` dan dites di `src/lib/__tests__/` (vitest).

## Gaya

- Sudut 8px untuk tombol dan kolom isian, 12px untuk kartu. Kartu = kelas `.glass` (kertas putih).
- Tanpa label huruf kapital.
- Status selalu pakai `StatusStamp`.
- JANGAN hapus gradien latar di `index.css` (`body` dan `html.dark body`).
- Aturan `html.dark .glass` harus tetap di `@layer components`.
- Semua tampilan harus benar di mode terang dan gelap.

## Line ending

- Git memakai `core.autocrlf=true`. Banyak file frontend memakai CRLF, sebagian LF:
  pertahankan line ending file yang diedit.
- Python di Windows dalam mode teks menulis CRLF. Saat mengedit lewat skrip, pakai mode biner
  atau `newline=''`. File Go dirapikan dengan `gofmt` (LF), itu tidak masalah.

## Tes

- Tes integrasi PostgreSQL aktif lewat variabel lingkungan dan masing-masing menjalankan semua
  migrasi di schema terpisah: `AUTH_INTEGRATION`, `PAYMENT_INTEGRATION`, `PLATFORM_BILLING_INTEGRATION`,
  `BILLING_INTEGRATION`, `REVENUE_INTEGRATION`, `DASHBOARD_INTEGRATION` (isi `1`).
- Paket `internal/services/payment` butuh sekitar 90 detik; jalankan di latar belakang.

## Sebelum selesai

Jalankan dan laporkan hasilnya apa adanya:

- Di `Backend/`: `gofmt -l internal cmd`, `go vet ./...`, `go test ./...`, dan tes integrasi yang
  relevan (dengan flag di atas).
- Di `Frontend/`: `npx tsc -b`, `npx vitest run`, `npm run build`.

Backend yang sedang berjalan (`jalankan-backend.bat`, port 8080) perlu di-restart agar endpoint
baru aktif. Frontend dev server di port 5173.
