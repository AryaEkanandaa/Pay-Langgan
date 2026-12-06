package delivery

import (
	"context"
	"strings"

	"github.com/jmoiron/sqlx"

	"pay-langgan/internal/config"
	"pay-langgan/internal/services/mailer"
)

// SenderName is the display name of customer emails: the business name with
// the platform, while the address stays MAIL_FROM (SPF/DKIM of our domain).
func SenderName(cfg *config.Config, business string) string {
	platform := strings.TrimSpace(cfg.MailFromName)
	if platform == "" {
		platform = "PayLanggan"
	}
	business = strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(business))
	if business == "" {
		return platform
	}
	if runes := []rune(business); len(runes) > 60 {
		business = string(runes[:60])
	}
	return business + " via " + platform
}

// Suppressed reports whether a recipient bounced permanently, complained or
// was blocked manually.
func Suppressed(ctx context.Context, db sqlx.QueryerContext, recipient string) (bool, error) {
	var suppressed bool
	err := sqlx.GetContext(ctx, db, &suppressed, `SELECT EXISTS(SELECT 1 FROM email_suppressions WHERE email=lower(trim($1)))`, recipient)
	return suppressed, err
}

// Send delivers or previews one rendered email and returns the final status
// ("sent", or "previewed" when EMAIL_DELIVERY_MODE=preview).
func Send(ctx context.Context, cfg *config.Config, previewName string, msg mailer.Message) (string, error) {
	if cfg.EmailDeliveryMode == "preview" {
		return "previewed", WritePreview(cfg.EmailPreviewDir, previewName, msg.HTML)
	}
	return "sent", mailer.Send(ctx, cfg, msg)
}
