// Package branding stores a business logo once, at upload time, in the asset
// store. Emails, previews and printed invoices then all use the same public
// URL; nothing writes logo files while sending email.
package branding

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	audit "pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/storage"
	"pay-langgan/internal/utils"
)

const (
	// MaxUploadBytes bounds the uploaded file.
	MaxUploadBytes = 1 << 20
	// The stored logo fits 300x120 pixels: displayed at up to 150x60, sharp
	// on high-density screens.
	maxWidth  = 300
	maxHeight = 120
	// maxSourcePixels rejects decompression bombs before decoding.
	maxSourcePixels = 25_000_000
)

// ErrInvalidImage means the upload is not a usable PNG or JPEG image.
var ErrInvalidImage = errors.New("logo harus gambar PNG atau JPG, maksimal 1 MB")

// ErrStorageUnavailable means no asset store is configured
// (ASSET_STORAGE and PUBLIC_ASSET_URL).
var ErrStorageUnavailable = errors.New("penyimpanan file belum diatur")

// Logo is the stored logo as saved in meta.invoice.
type Logo struct {
	URL    string `json:"logo_url"`
	Width  int    `json:"logo_width"`
	Height int    `json:"logo_height"`
}

// Process decodes a PNG or JPEG, scales it down to fit 300x120 (never up) and
// re-encodes it as PNG. Re-encoding drops metadata and any trailing data.
func Process(data []byte) ([]byte, int, int, error) {
	if len(data) == 0 || len(data) > MaxUploadBytes {
		return nil, 0, 0, ErrInvalidImage
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > maxSourcePixels {
		return nil, 0, 0, ErrInvalidImage
	}
	var source image.Image
	if format == "png" {
		source, err = png.Decode(bytes.NewReader(data))
	} else {
		source, err = jpeg.Decode(bytes.NewReader(data))
	}
	if err != nil {
		return nil, 0, 0, ErrInvalidImage
	}
	width, height := fit(cfg.Width, cfg.Height)
	target := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(target, target.Bounds(), source, source.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	if err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, target); err != nil {
		return nil, 0, 0, err
	}
	return out.Bytes(), width, height, nil
}

func fit(width, height int) (int, int) {
	if width <= maxWidth && height <= maxHeight {
		return width, height
	}
	scale := min(float64(maxWidth)/float64(width), float64(maxHeight)/float64(height))
	return max(1, int(float64(width)*scale+0.5)), max(1, int(float64(height)*scale+0.5))
}

// Key is the content-addressed storage key of a processed logo.
func Key(businessID string, data []byte) string {
	sum := sha256.Sum256(data)
	return "logos/" + businessID + "/" + hex.EncodeToString(sum[:]) + ".png"
}

// Service uploads and removes business logos.
type Service struct {
	db    *database.DB
	store storage.Store
}

func NewService(db *database.DB, store storage.Store) *Service {
	return &Service{db: db, store: store}
}

func currentLogo(ctx context.Context, tx interface {
	GetContext(context.Context, any, string, ...any) error
}, businessID string) (string, error) {
	var logo string
	err := tx.GetContext(ctx, &logo, `SELECT COALESCE(meta->'invoice'->>'logo_url','') FROM businesses WHERE id=$1 FOR UPDATE`, businessID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", utils.ErrNotFound
	}
	return logo, err
}

// auditURL keeps audit entries small: a legacy data: logo is not copied.
func auditURL(value string) string {
	if len(value) > 5 && value[:5] == "data:" {
		return "(logo lama tersimpan langsung)"
	}
	return value
}

// PlatformOwnerID is the folder of the PayLanggan logo on platform invoices.
const PlatformOwnerID = "00000000-0000-0000-0000-000000000000"

// Store resizes a logo and stores it under ownerID without saving it to any
// settings. The object is immutable and content-addressed: storing it before
// the database update is safe, and a retry stores the same bytes again.
func (s *Service) Store(ctx context.Context, ownerID string, data []byte) (Logo, error) {
	if s.store == nil {
		return Logo{}, ErrStorageUnavailable
	}
	processed, width, height, err := Process(data)
	if err != nil {
		return Logo{}, err
	}
	key := Key(ownerID, processed)
	if err = s.store.Put(ctx, key, "image/png", processed); err != nil {
		return Logo{}, fmt.Errorf("store logo: %w", err)
	}
	return Logo{URL: s.store.PublicURL(key), Width: width, Height: height}, nil
}

// Upload stores a new logo and points meta.invoice at it.
func (s *Service) Upload(ctx context.Context, businessID, actorID string, data []byte) (Logo, error) {
	logo, err := s.Store(ctx, businessID, data)
	if err != nil {
		return Logo{}, err
	}
	patch, err := json.Marshal(logo)
	if err != nil {
		return Logo{}, err
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Logo{}, err
	}
	defer tx.Rollback()
	previous, err := currentLogo(ctx, tx, businessID)
	if err != nil {
		return Logo{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE businesses SET meta=jsonb_set(meta,'{invoice}',COALESCE(meta->'invoice','{}'::jsonb)||$2::jsonb),updated_at=(NOW() AT TIME ZONE 'UTC') WHERE id=$1`, businessID, string(patch)); err != nil {
		return Logo{}, err
	}
	entry := audit.Entry(businessID, actorID, "update_business_logo", "business", businessID,
		models.JSONMap{"logo_url": auditURL(previous)}, models.JSONMap{"logo_url": logo.URL})
	if err = audit.Record(ctx, tx, entry); err != nil {
		return Logo{}, err
	}
	return logo, tx.Commit()
}

// Remove clears the logo; emails then show the business name.
func (s *Service) Remove(ctx context.Context, businessID, actorID string) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	previous, err := currentLogo(ctx, tx, businessID)
	if err != nil || previous == "" {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE businesses SET meta=jsonb_set(meta,'{invoice}',COALESCE(meta->'invoice','{}'::jsonb)-'logo_url'-'logo_width'-'logo_height'),updated_at=(NOW() AT TIME ZONE 'UTC') WHERE id=$1`, businessID); err != nil {
		return err
	}
	entry := audit.Entry(businessID, actorID, "remove_business_logo", "business", businessID, models.JSONMap{"logo_url": auditURL(previous)}, nil)
	if err = audit.Record(ctx, tx, entry); err != nil {
		return err
	}
	return tx.Commit()
}
