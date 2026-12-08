package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"

	"pay-langgan/internal/models"
	audit "pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/services/branding"
	"pay-langgan/internal/services/identity"
	"pay-langgan/internal/services/platformbilling"
	"pay-langgan/internal/utils"
)

// Platform invoices are not emailed with business email settings, so these
// keys of the business invoice settings are not stored for PayLanggan.
var unusedSellerKeys = []string{"emails", "email_subject", "email_message", "reply_to", "auto_send"}

const maxSellerSettingsBytes = 16 << 10

// InvoiceSettingsInput is the Super Admin's edit of PayLanggan's invoice
// identity: the same meta.invoice object a business saves.
type InvoiceSettingsInput struct {
	Name string         `json:"name"`
	Meta models.JSONMap `json:"meta"`
}

// InvoiceSettings returns PayLanggan's billing identity and invoice design.
func (s *Service) InvoiceSettings(ctx context.Context) (*platformbilling.Seller, error) {
	return platformbilling.LoadSeller(ctx, s.db)
}

func invoiceObject(meta models.JSONMap) (map[string]interface{}, bool) {
	settings, ok := meta["invoice"].(map[string]interface{})
	return settings, ok
}

// UpdateInvoiceSettings saves the seller name and invoice settings. The logo
// is changed only through the logo upload; a pasted URL must be a public
// HTTPS image, as for businesses.
func (s *Service) UpdateInvoiceSettings(ctx context.Context, input InvoiceSettingsInput, actorID string) (*platformbilling.Seller, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return nil, fmt.Errorf("%w: nama penagih wajib diisi, maksimal 255 karakter", utils.ErrBadRequest)
	}
	next, ok := invoiceObject(input.Meta)
	if !ok {
		return nil, fmt.Errorf("%w: pengaturan invoice tidak valid", utils.ErrBadRequest)
	}
	for _, key := range unusedSellerKeys {
		delete(next, key)
	}
	err := s.withTx(ctx, func(tx *sqlx.Tx) error {
		var current struct {
			Name    string          `db:"seller_name"`
			Invoice json.RawMessage `db:"invoice"`
		}
		if err := tx.GetContext(ctx, &current, `SELECT seller_name,invoice FROM platform_settings FOR UPDATE`); err != nil {
			return err
		}
		stored := map[string]interface{}{}
		if err := json.Unmarshal(current.Invoice, &stored); err != nil {
			return err
		}
		if err := identity.KeepInvoiceLogo(models.JSONMap{"invoice": stored}, models.JSONMap{"invoice": next}); err != nil {
			if errors.Is(err, identity.ErrInvalidLogoURL) {
				return fmt.Errorf("%w: %s", utils.ErrBadRequest, err.Error())
			}
			return err
		}
		raw, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if len(raw) > maxSellerSettingsBytes {
			return fmt.Errorf("%w: pengaturan invoice terlalu panjang", utils.ErrBadRequest)
		}
		if _, err = tx.ExecContext(ctx, `UPDATE platform_settings SET seller_name=$1,invoice=$2,updated_at=NOW()`, name, string(raw)); err != nil {
			return err
		}
		return audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{ActorID: actorID, Action: "update_platform_invoice_settings",
			EntityType: "platform_settings", EntityID: "invoice",
			OldValue: models.JSONMap{"name": current.Name, "invoice": auditable(stored)},
			NewValue: models.JSONMap{"name": name, "invoice": auditable(next)}})
	})
	if err != nil {
		return nil, err
	}
	return s.InvoiceSettings(ctx)
}

// auditable drops a legacy embedded logo so audit rows stay small.
func auditable(settings map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(settings))
	for key, value := range settings {
		out[key] = value
	}
	if logo, _ := out["logo_url"].(string); strings.HasPrefix(logo, "data:") {
		out["logo_url"] = "(logo tersimpan langsung)"
	}
	return out
}

// SetPlatformLogo points the invoice settings at a logo already stored by
// branding.Service.Store.
func (s *Service) SetPlatformLogo(ctx context.Context, logo branding.Logo, actorID string) error {
	patch, err := json.Marshal(logo)
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sqlx.Tx) error {
		var previous string
		if err := tx.GetContext(ctx, &previous, `SELECT COALESCE(invoice->>'logo_url','') FROM platform_settings FOR UPDATE`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE platform_settings SET invoice=invoice||$1::jsonb,updated_at=NOW()`, string(patch)); err != nil {
			return err
		}
		return audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{ActorID: actorID, Action: "update_platform_logo",
			EntityType: "platform_settings", EntityID: "invoice",
			OldValue: models.JSONMap{"logo_url": auditable(map[string]interface{}{"logo_url": previous})["logo_url"]},
			NewValue: models.JSONMap{"logo_url": logo.URL}})
	})
}

// RemovePlatformLogo clears the logo on platform invoices.
func (s *Service) RemovePlatformLogo(ctx context.Context, actorID string) error {
	return s.withTx(ctx, func(tx *sqlx.Tx) error {
		var previous string
		if err := tx.GetContext(ctx, &previous, `SELECT COALESCE(invoice->>'logo_url','') FROM platform_settings FOR UPDATE`); err != nil {
			return err
		}
		if previous == "" {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE platform_settings SET invoice=invoice-'logo_url'-'logo_width'-'logo_height',updated_at=NOW()`); err != nil {
			return err
		}
		return audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{ActorID: actorID, Action: "remove_platform_logo",
			EntityType: "platform_settings", EntityID: "invoice",
			OldValue: models.JSONMap{"logo_url": auditable(map[string]interface{}{"logo_url": previous})["logo_url"]}})
	})
}

// PlatformInvoiceDocument reads any platform invoice for printing.
func (s *Service) PlatformInvoiceDocument(ctx context.Context, invoiceID string) (*platformbilling.InvoiceDocument, error) {
	return platformbilling.LoadInvoiceDocument(ctx, s.db, "", invoiceID)
}
