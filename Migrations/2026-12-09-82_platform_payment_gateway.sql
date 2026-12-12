-- +goose Up
-- Kunci Xendit PayLanggan (tagihan langganan platform) diatur Super Admin,
-- tidak lagi harus dari .env. Tanpa baris di tabel ini, API dan worker tetap
-- memakai XENDIT_SECRET_KEY dan XENDIT_CALLBACK_TOKEN.
--
-- Kredensial disegel secretvault (PAYMENT_CREDENTIAL_ENCRYPTION_KEY) seperti
-- business_payment_gateways. Kredensial sebelumnya disimpan sampai
-- previous_valid_until supaya webhook pembayaran yang dibuat dengan kunci lama
-- masih diterima.
--
-- Untuk database yang sudah berisi data, terapkan dengan
-- Backend/.tmp/platform-gateway-migration.

CREATE TABLE platform_payment_gateway (
    -- Hanya satu baris.
    id BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    provider VARCHAR(20) NOT NULL DEFAULT 'xendit' CHECK (provider = 'xendit'),
    environment VARCHAR(12) NOT NULL CHECK (environment IN ('sandbox', 'production')),
    encrypted_credentials BYTEA NOT NULL,
    -- Empat karakter terakhir secret key, untuk dikenali di konsol.
    key_hint VARCHAR(8) NOT NULL,
    previous_credentials BYTEA,
    previous_valid_until TIMESTAMPTZ,
    -- Naik setiap kali disimpan; API dan worker memuat ulang kunci saat berubah.
    version INTEGER NOT NULL DEFAULT 1 CHECK (version > 0),
    verified_at TIMESTAMPTZ,
    updated_by UUID,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((previous_credentials IS NULL) = (previous_valid_until IS NULL))
);

-- Tenant tidak membaca kunci platform. Worker (tagihan, webhook, debit
-- otomatis) hanya membaca; platform mengubahnya.
ALTER TABLE platform_payment_gateway ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_payment_gateway FORCE ROW LEVEL SECURITY;
CREATE POLICY gateway_read ON platform_payment_gateway FOR SELECT
 TO paylanggan_worker, paylanggan_platform USING (true);
CREATE POLICY platform_insert ON platform_payment_gateway FOR INSERT TO paylanggan_platform WITH CHECK (true);
CREATE POLICY platform_update ON platform_payment_gateway FOR UPDATE TO paylanggan_platform USING (true) WITH CHECK (true);
CREATE POLICY platform_delete ON platform_payment_gateway FOR DELETE TO paylanggan_platform USING (true);
GRANT SELECT ON platform_payment_gateway TO paylanggan_worker, paylanggan_platform;
GRANT INSERT, UPDATE, DELETE ON platform_payment_gateway TO paylanggan_platform;

-- Email ke semua Super Admin saat kunci diganti atau dihapus: email platform
-- tanpa bisnis.
ALTER TABLE platform_email_deliveries ALTER COLUMN business_id DROP NOT NULL;
ALTER TABLE platform_email_deliveries DROP CONSTRAINT platform_email_deliveries_kind_check;
ALTER TABLE platform_email_deliveries ADD CONSTRAINT platform_email_deliveries_kind_check
    CHECK (kind IN ('trial_ending','invoice_due','inactive_soon','inactive_tomorrow','inactive','price_change','gateway_changed'));
ALTER TABLE platform_email_deliveries ADD CONSTRAINT platform_email_deliveries_business_check
    CHECK (business_id IS NOT NULL OR kind = 'gateway_changed');
DROP POLICY platform_write ON platform_email_deliveries;
CREATE POLICY platform_write ON platform_email_deliveries FOR INSERT TO paylanggan_platform
    WITH CHECK (kind IN ('price_change', 'gateway_changed'));

-- +goose Down
DROP POLICY platform_write ON platform_email_deliveries;
CREATE POLICY platform_write ON platform_email_deliveries FOR INSERT TO paylanggan_platform WITH CHECK (kind = 'price_change');
DELETE FROM platform_email_deliveries WHERE kind = 'gateway_changed';
ALTER TABLE platform_email_deliveries DROP CONSTRAINT platform_email_deliveries_business_check;
ALTER TABLE platform_email_deliveries DROP CONSTRAINT platform_email_deliveries_kind_check;
ALTER TABLE platform_email_deliveries ADD CONSTRAINT platform_email_deliveries_kind_check
    CHECK (kind IN ('trial_ending','invoice_due','inactive_soon','inactive_tomorrow','inactive','price_change'));
ALTER TABLE platform_email_deliveries ALTER COLUMN business_id SET NOT NULL;
DROP TABLE platform_payment_gateway;
