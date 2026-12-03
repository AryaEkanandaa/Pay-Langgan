-- +goose Up
-- paylanggan.js reports once per page view that it runs on the business's
-- website. Only the latest sighting is kept: when, on which origin, and how
-- many checkout buttons the page had. The ping is written at most once a
-- minute per site. merchant_embed_sites already has its RLS policy and the
-- table-wide grants for paylanggan_tenant and paylanggan_worker, which cover
-- these columns; the resolver and platform roles keep their column grants.
ALTER TABLE merchant_embed_sites
    ADD COLUMN last_seen_at TIMESTAMPTZ,
    ADD COLUMN last_seen_origin VARCHAR(255),
    ADD COLUMN last_seen_buttons INT CHECK (last_seen_buttons BETWEEN 0 AND 1000);

-- +goose Down
ALTER TABLE merchant_embed_sites
    DROP COLUMN last_seen_buttons,
    DROP COLUMN last_seen_origin,
    DROP COLUMN last_seen_at;
