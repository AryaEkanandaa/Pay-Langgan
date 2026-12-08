-- +goose Up
-- Paket PayLanggan yang diatur Super Admin, masa coba 7 hari, masa tenggang
-- 7 hari dan mode tidak aktif (rencana katalog paket platform, fase 1).
--
-- Kolom waktu baru di platform_subscriptions dan platform_invoices memakai
-- TIMESTAMP berisi UTC seperti kolom lain di kedua tabel itu, supaya
-- perbandingan dengan paid_through dan period_start tetap satu jenis.
--
-- Untuk database yang sudah berisi data, terapkan dengan
-- Backend/.tmp/platform-plans-migration.

CREATE TABLE platform_plans (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(50) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL CHECK (length(btrim(name)) > 0),
    monthly_price BIGINT NOT NULL CHECK (monthly_price BETWEEN 10000 AND 100000000),
    trial_days INTEGER NOT NULL DEFAULT 7 CHECK (trial_days BETWEEN 0 AND 60),
    -- Poin keunggulan yang tampil di kartu harga landing page.
    landing_features TEXT[] NOT NULL DEFAULT '{}' CHECK (cardinality(landing_features) <= 12),
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    -- Harga baru berlaku untuk tagihan yang periodenya mulai pada atau
    -- setelah pending_price_effective_at (30 hari setelah disimpan).
    pending_price BIGINT CHECK (pending_price BETWEEN 10000 AND 100000000),
    pending_price_effective_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((pending_price IS NULL) = (pending_price_effective_at IS NULL)),
    -- Paket bawaan untuk pendaftaran baru selalu aktif.
    CHECK (NOT is_default OR active)
);
CREATE UNIQUE INDEX uq_platform_plans_default ON platform_plans(is_default) WHERE is_default;

INSERT INTO platform_plans (code, name, monthly_price, trial_days, landing_features, is_default, sort_order)
VALUES ('paylanggan_monthly', 'PayLanggan Bulanan', 300000, 7, ARRAY[
    'Katalog layanan, produk, paket, dan add-on',
    'Pelanggan dan langganan tanpa batas',
    'Invoice dan email tagihan otomatis',
    'Pembayaran lewat Xendit dan Midtrans',
    'Kupon, trial, dan bayar otomatis tiap bulan',
    'Halaman bayar untuk pelanggan, bisa dipasang di situs Anda',
    'Laporan pendapatan yang bisa diunduh',
    'Tim dengan peran Admin, Sales, dan Finance'
], TRUE, 0);

-- Paket bawaan, dipakai sebagai nilai bawaan plan_id langganan dan tagihan.
CREATE FUNCTION paylanggan_default_platform_plan() RETURNS UUID
    LANGUAGE sql STABLE AS $$ SELECT id FROM platform_plans WHERE is_default $$;

-- Semua role membaca paket (halaman publik, penagihan, dashboard); hanya
-- platform yang mengubahnya. Worker hanya memindahkan harga terjadwal ke
-- harga berlaku.
ALTER TABLE platform_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_plans FORCE ROW LEVEL SECURITY;
CREATE POLICY plans_read ON platform_plans FOR SELECT
 TO paylanggan_tenant, paylanggan_identity, paylanggan_worker, paylanggan_platform USING (true);
CREATE POLICY worker_scope ON platform_plans FOR UPDATE TO paylanggan_worker USING (true) WITH CHECK (true);
CREATE POLICY platform_write ON platform_plans FOR UPDATE TO paylanggan_platform USING (true) WITH CHECK (true);
GRANT SELECT ON platform_plans TO paylanggan_tenant, paylanggan_identity, paylanggan_worker, paylanggan_platform;
GRANT UPDATE (monthly_price, pending_price, pending_price_effective_at, updated_at) ON platform_plans TO paylanggan_worker;
GRANT UPDATE (name, monthly_price, trial_days, landing_features, active, sort_order,
 pending_price, pending_price_effective_at, updated_at) ON platform_plans TO paylanggan_platform;

-- Langganan PayLanggan per bisnis.
ALTER TABLE platform_subscriptions DROP CONSTRAINT platform_subscriptions_status_check;
ALTER TABLE platform_subscriptions ADD CONSTRAINT platform_subscriptions_status_check
    CHECK (status IN ('pending','trialing','active','past_due','inactive','cancelled'));
ALTER TABLE platform_subscriptions ADD COLUMN plan_id UUID REFERENCES platform_plans(id);
-- Nominal debit otomatis yang disetujui admin. Tagihan di atasnya tidak
-- didebit otomatis dan harus dibayar manual sampai admin menyetujui lagi.
ALTER TABLE platform_subscriptions ADD COLUMN consented_amount BIGINT CHECK (consented_amount > 0);
ALTER TABLE platform_subscriptions ADD COLUMN trial_ends_at TIMESTAMP;
-- Akhir masa tenggang: setelah lewat tanpa pembayaran, status menjadi inactive.
-- Kosong pada past_due berarti 7 hari setelah paid_through.
ALTER TABLE platform_subscriptions ADD COLUMN grace_ends_at TIMESTAMP;
ALTER TABLE platform_subscriptions ADD COLUMN inactive_at TIMESTAMP;
-- Kapan bisnis yang tidak aktif membayar lagi: perpanjangan pelanggan yang
-- jatuh tempo sebelum waktu ini hanya diterbitkan untuk periode berjalan.
ALTER TABLE platform_subscriptions ADD COLUMN reactivated_at TIMESTAMP;
ALTER TABLE platform_subscriptions ADD CONSTRAINT platform_subscriptions_trial_check
    CHECK (status <> 'trialing' OR trial_ends_at IS NOT NULL);
CREATE INDEX idx_platform_subscriptions_trial_due ON platform_subscriptions(trial_ends_at) WHERE status = 'trialing';
CREATE INDEX idx_platform_subscriptions_grace_due ON platform_subscriptions(grace_ends_at) WHERE status = 'past_due';

UPDATE platform_subscriptions SET plan_id = (SELECT id FROM platform_plans WHERE is_default);
-- Persetujuan lama menyebut Rp300.000.
UPDATE platform_subscriptions SET consented_amount = 300000 WHERE auto_renew_consent_at IS NOT NULL;
-- Bisnis yang belum pernah membayar mendapat masa coba 7 hari dari rilis ini.
UPDATE platform_subscriptions SET status = 'trialing',
    trial_ends_at = (NOW() AT TIME ZONE 'UTC') + INTERVAL '7 days', updated_at = (NOW() AT TIME ZONE 'UTC')
 WHERE status = 'pending' AND paid_through IS NULL;
INSERT INTO platform_subscriptions (business_id, status, plan_id, trial_ends_at)
SELECT b.id, 'trialing', (SELECT id FROM platform_plans WHERE is_default), (NOW() AT TIME ZONE 'UTC') + INTERVAL '7 days'
  FROM businesses b
 WHERE NOT b.deleted AND NOT EXISTS (SELECT 1 FROM platform_subscriptions s WHERE s.business_id = b.id);
-- Yang sudah menunggak juga mendapat 7 hari tenggang dari rilis, bukan dari
-- jatuh temponya, supaya tidak langsung menjadi tidak aktif.
UPDATE platform_subscriptions SET grace_ends_at = (NOW() AT TIME ZONE 'UTC') + INTERVAL '8 days'
 WHERE status = 'past_due';
ALTER TABLE platform_subscriptions ALTER COLUMN plan_id SET DEFAULT paylanggan_default_platform_plan();
ALTER TABLE platform_subscriptions ALTER COLUMN plan_id SET NOT NULL;

-- Bisnis baru dibuat di pool identity saat mendaftar, sekaligus masa cobanya.
CREATE POLICY identity_scope ON platform_subscriptions FOR INSERT TO paylanggan_identity WITH CHECK (status = 'trialing');
GRANT INSERT (business_id, status, plan_id, trial_ends_at, created_at, updated_at) ON platform_subscriptions TO paylanggan_identity;
-- Konsol platform: tandai lunas dan perpanjang manual juga mengaktifkan lagi.
GRANT UPDATE (grace_ends_at, inactive_at, reactivated_at, trial_ends_at) ON platform_subscriptions TO paylanggan_platform;

-- Tagihan PayLanggan mengikuti harga paket, bukan lagi tetap Rp300.000.
ALTER TABLE platform_invoices DROP CONSTRAINT platform_invoices_amount_check;
ALTER TABLE platform_invoices ADD CONSTRAINT platform_invoices_amount_check CHECK (amount > 0);
ALTER TABLE platform_invoices ALTER COLUMN amount DROP DEFAULT;
ALTER TABLE platform_invoices DROP CONSTRAINT platform_invoices_status_check;
-- void: tagihan menunggak yang dibatalkan saat bisnis menjadi tidak aktif.
ALTER TABLE platform_invoices ADD CONSTRAINT platform_invoices_status_check CHECK (status IN ('pending','paid','void'));
ALTER TABLE platform_invoices ADD COLUMN plan_id UUID REFERENCES platform_plans(id);
ALTER TABLE platform_invoices ADD COLUMN voided_at TIMESTAMP;
UPDATE platform_invoices SET plan_id = (SELECT id FROM platform_plans WHERE is_default);
ALTER TABLE platform_invoices ALTER COLUMN plan_id SET DEFAULT paylanggan_default_platform_plan();
ALTER TABLE platform_invoices ALTER COLUMN plan_id SET NOT NULL;
ALTER TABLE platform_invoices ADD CONSTRAINT platform_invoices_void_check CHECK ((status = 'void') = (voided_at IS NOT NULL));

-- Email PayLanggan ke admin bisnis: pengingat masa coba, tagihan, mode tidak
-- aktif, dan perubahan harga. dedupe_key membuat setiap pengingat terkirim
-- sekali, misalnya 'trial_ending:<business>:<trial_ends_at>'.
CREATE TABLE platform_email_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    kind VARCHAR(40) NOT NULL CHECK (kind IN ('trial_ending','invoice_due','inactive_soon','inactive_tomorrow',
        'inactive','price_change')),
    dedupe_key VARCHAR(200) NOT NULL UNIQUE,
    recipient TEXT NOT NULL,
    -- Isi yang dirender: tanggal, nominal, nama paket.
    props JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(20) NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','sending','sent','previewed','failed','cancelled')),
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error VARCHAR(60),
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_platform_email_deliveries_queue ON platform_email_deliveries(created_at, id) WHERE status IN ('queued','sending');
CREATE INDEX idx_platform_email_deliveries_business ON platform_email_deliveries(business_id, created_at DESC, id DESC);
ALTER TABLE platform_email_deliveries ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_email_deliveries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON platform_email_deliveries
 USING (business_id = paylanggan_business_scope()) WITH CHECK (business_id = paylanggan_business_scope());
CREATE POLICY worker_scope ON platform_email_deliveries TO paylanggan_worker USING (true) WITH CHECK (true);
CREATE POLICY platform_read ON platform_email_deliveries FOR SELECT TO paylanggan_platform USING (true);
CREATE POLICY platform_write ON platform_email_deliveries FOR INSERT TO paylanggan_platform WITH CHECK (kind = 'price_change');
-- Bisnis tidak membaca antrean ini; worker mengirim, platform mengantrekan
-- email perubahan harga.
GRANT SELECT, INSERT, UPDATE, DELETE ON platform_email_deliveries TO paylanggan_worker;
GRANT SELECT (id, business_id, kind, recipient, status, attempts, last_error, sent_at, created_at),
 INSERT (business_id, kind, dedupe_key, recipient, props) ON platform_email_deliveries TO paylanggan_platform;

-- +goose Down
DROP TABLE platform_email_deliveries;
ALTER TABLE platform_invoices DROP CONSTRAINT platform_invoices_void_check;
ALTER TABLE platform_invoices DROP COLUMN voided_at;
ALTER TABLE platform_invoices DROP COLUMN plan_id;
ALTER TABLE platform_invoices DROP CONSTRAINT platform_invoices_status_check;
UPDATE platform_invoices SET status = 'pending' WHERE status = 'void';
ALTER TABLE platform_invoices ADD CONSTRAINT platform_invoices_status_check CHECK (status IN ('pending','paid'));
ALTER TABLE platform_invoices ALTER COLUMN amount SET DEFAULT 300000;
ALTER TABLE platform_invoices DROP CONSTRAINT platform_invoices_amount_check;
ALTER TABLE platform_invoices ADD CONSTRAINT platform_invoices_amount_check CHECK (amount = 300000);
REVOKE UPDATE (grace_ends_at, inactive_at, reactivated_at, trial_ends_at) ON platform_subscriptions FROM paylanggan_platform;
REVOKE INSERT ON platform_subscriptions FROM paylanggan_identity;
DROP POLICY identity_scope ON platform_subscriptions;
DROP INDEX idx_platform_subscriptions_grace_due;
DROP INDEX idx_platform_subscriptions_trial_due;
ALTER TABLE platform_subscriptions DROP CONSTRAINT platform_subscriptions_trial_check;
ALTER TABLE platform_subscriptions DROP COLUMN reactivated_at;
ALTER TABLE platform_subscriptions DROP COLUMN inactive_at;
ALTER TABLE platform_subscriptions DROP COLUMN grace_ends_at;
ALTER TABLE platform_subscriptions DROP COLUMN trial_ends_at;
ALTER TABLE platform_subscriptions DROP COLUMN consented_amount;
ALTER TABLE platform_subscriptions DROP COLUMN plan_id;
ALTER TABLE platform_subscriptions DROP CONSTRAINT platform_subscriptions_status_check;
UPDATE platform_subscriptions SET status = 'pending' WHERE status = 'trialing';
UPDATE platform_subscriptions SET status = 'past_due' WHERE status = 'inactive';
ALTER TABLE platform_subscriptions ADD CONSTRAINT platform_subscriptions_status_check
    CHECK (status IN ('pending','active','past_due','cancelled'));
DROP TABLE platform_plans;
DROP FUNCTION paylanggan_default_platform_plan();
