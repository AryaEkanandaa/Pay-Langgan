-- +goose Up
-- Identitas penagih dan tampilan invoice PayLanggan (tagihan platform ke
-- bisnis). Isi kolom invoice sama dengan businesses.meta.invoice, jadi
-- halaman pengaturan dan cetak invoice bisnis dipakai ulang.
--
-- Untuk database yang sudah berisi data, terapkan dengan
-- Backend/.tmp/platform-settings-migration.

CREATE TABLE platform_settings (
    -- Hanya satu baris.
    id BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    seller_name VARCHAR(255) NOT NULL DEFAULT 'PayLanggan' CHECK (length(btrim(seller_name)) > 0),
    invoice JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(invoice) = 'object'),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO platform_settings DEFAULT VALUES;

-- Bisnis membaca identitas penagih untuk mencetak tagihannya (pool tenant
-- dan worker); hanya platform yang mengubahnya.
ALTER TABLE platform_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY settings_read ON platform_settings FOR SELECT
 TO paylanggan_tenant, paylanggan_worker, paylanggan_platform USING (true);
CREATE POLICY platform_write ON platform_settings FOR UPDATE TO paylanggan_platform USING (true) WITH CHECK (true);
GRANT SELECT ON platform_settings TO paylanggan_tenant, paylanggan_worker, paylanggan_platform;
GRANT UPDATE (seller_name, invoice, updated_at) ON platform_settings TO paylanggan_platform;

-- +goose Down
DROP TABLE platform_settings;
