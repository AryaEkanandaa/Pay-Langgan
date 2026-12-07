package payment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"pay-langgan/internal/utils"
)

// ErrEmbedOriginMismatch: the ping did not come from the website registered
// for the site, or no website is registered yet.
var ErrEmbedOriginMismatch = errors.New("embed ping origin is not the registered website")

// MaxEmbedButtons caps the button count a page can report.
const MaxEmbedButtons = 1000

func (site *EmbedSite) setInstallStatus() {
	site.InstallStatus = "not_seen"
	if site.Origin != "" && site.LastSeenAt != nil && site.LastSeenOrigin != nil && *site.LastSeenOrigin == site.Origin {
		site.InstallStatus = "installed"
	}
}

// UpdateEmbedSiteOrigin registers (or clears, with "") the website where the
// script is installed. The install check starts over for the new website.
func (s *MerchantIntegrationService) UpdateEmbedSiteOrigin(ctx context.Context, businessID, siteID, rawOrigin string) (*EmbedSite, error) {
	origin := ""
	if strings.TrimSpace(rawOrigin) != "" {
		var err error
		if origin, err = normalizeEmbedOrigin(rawOrigin); err != nil {
			return nil, err
		}
	}
	if len(origin) > 255 {
		return nil, fmt.Errorf("%w: alamat website terlalu panjang", utils.ErrBadRequest)
	}
	var site EmbedSite
	err := s.db.GetContext(ctx, &site, `UPDATE merchant_embed_sites SET origin=$3::varchar,
 last_seen_at=CASE WHEN origin=$3::varchar THEN last_seen_at END,
 last_seen_origin=CASE WHEN origin=$3::varchar THEN last_seen_origin END,
 last_seen_buttons=CASE WHEN origin=$3::varchar THEN last_seen_buttons END
 WHERE id=$1 AND business_id=$2 AND revoked_at IS NULL RETURNING `+embedSiteColumns, siteID, businessID, origin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, utils.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	site.setInstallStatus()
	return &site, nil
}

// RecordEmbedPing notes that paylanggan.js ran on a page of the registered
// website. It writes at most once a minute per site; a throttled ping returns
// (false, nil). The caller learns nothing about the business either way.
func (s *MerchantIntegrationService) RecordEmbedPing(ctx context.Context, publicID, rawOrigin string, buttons int) (bool, error) {
	if !strings.HasPrefix(publicID, "pl_site_") || len(publicID) > 64 {
		return false, utils.ErrNotFound
	}
	origin, err := normalizeEmbedOrigin(rawOrigin)
	if err != nil || strings.TrimSpace(rawOrigin) == "" {
		return false, ErrEmbedOriginMismatch
	}
	buttons = max(0, min(buttons, MaxEmbedButtons))
	var registered string
	err = s.db.GetContext(ctx, &registered, `SELECT origin FROM merchant_embed_sites WHERE public_id=$1 AND revoked_at IS NULL`, publicID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, utils.ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if registered == "" || registered != origin {
		return false, ErrEmbedOriginMismatch
	}
	result, err := s.db.ExecContext(ctx, `UPDATE merchant_embed_sites SET last_seen_at=NOW(),last_seen_origin=$2::varchar,last_seen_buttons=$3
 WHERE public_id=$1 AND revoked_at IS NULL AND origin=$2::varchar
 AND (last_seen_at IS NULL OR last_seen_at <= NOW()-INTERVAL '1 minute' OR last_seen_origin IS DISTINCT FROM $2::varchar)`, publicID, origin, buttons)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}
