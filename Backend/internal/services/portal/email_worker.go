package portal

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"fmt"

	"pay-langgan/internal/services/billing"
	"pay-langgan/internal/services/delivery"
	"pay-langgan/internal/services/emailrender"
	"pay-langgan/internal/services/mailer"
)

// linkMinutes is the lifetime of a portal sign-in link (see RequestLink).
const linkMinutes = 15

type portalEmailJob struct {
	ID        string `db:"id"`
	Recipient string `db:"recipient"`
	Nonce     []byte `db:"nonce"`
	Hash      []byte `db:"token_hash"`
	Attempts  int    `db:"attempts"`
	SiteID    string `db:"site_id"`
}

// RunEmailBatch sends up to 20 queued portal sign-in links.
func (s *Service) RunEmailBatch(ctx context.Context) error {
	if s.cfg.EmailDeliveryMode == "disabled" {
		return nil
	}
	base, err := s.baseURL()
	if err != nil {
		return err
	}
	spec := delivery.PortalLinks
	// A link whose site was revoked, whose business stopped, or whose
	// customer no longer matches is not sent.
	if _, err = s.db.ExecContext(ctx, `UPDATE customer_portal_requests r SET status='cancelled',nonce=NULL,last_error='link_not_applicable'
 WHERE status IN ('queued','sending') AND next_attempt_at<=NOW() AND (used_at IS NOT NULL OR NOT EXISTS(
 SELECT 1 FROM merchant_embed_sites es JOIN businesses b ON b.id=es.business_id JOIN customers c ON c.business_id=b.id
 WHERE es.id=r.site_id AND es.revoked_at IS NULL AND b.status='active' AND NOT b.deleted AND lower(trim(c.email))=r.recipient))`); err != nil {
		return err
	}
	if err = delivery.Expire(ctx, s.db, spec, "cancelled"); err != nil {
		return err
	}
	if err = delivery.Sweep(ctx, s.db, spec); err != nil {
		return err
	}
	for _, query := range []string{
		`DELETE FROM customer_portal_sessions WHERE expires_at<=NOW()`,
		`DELETE FROM portal_checkout_access WHERE expires_at<=NOW()`,
		`DELETE FROM customer_portal_requests WHERE expires_at<NOW()-INTERVAL '30 days'`,
	} {
		if _, err = s.db.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	for count := 0; count < s.cfg.EmailBatchLimit() && ctx.Err() == nil; count++ {
		var job portalEmailJob
		ok, err := delivery.Claim(ctx, s.db, spec, "id,recipient,nonce,token_hash,attempts,site_id", &job)
		if err != nil || !ok {
			return err
		}
		if err = s.deliverPortalLink(ctx, base, &job); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) deliverPortalLink(ctx context.Context, base string, job *portalEmailJob) error {
	spec := delivery.PortalLinks
	retry := func(cause error) error {
		_, err := delivery.Retry(ctx, s.db, spec, job.ID, job.Attempts, cause)
		return err
	}
	token := magicToken(s.cfg.JWTSecret, job.Nonce)
	if len(job.Nonce) != 32 || !hmac.Equal(tokenHash(token), job.Hash) {
		return retry(delivery.Permanent("token_invalid", fmt.Errorf("portal link nonce does not match its hash")))
	}
	if suppressed, err := delivery.Suppressed(ctx, s.db, job.Recipient); err != nil {
		return retry(err)
	} else if suppressed {
		return delivery.Cancel(ctx, s.db, spec, job.ID, job.Attempts, "recipient_suppressed")
	}
	var site struct {
		PublicID string          `db:"public_id"`
		Business string          `db:"name"`
		Settings json.RawMessage `db:"settings"`
	}
	if err := s.db.GetContext(ctx, &site, `SELECT es.public_id,b.name,COALESCE(b.meta->'invoice','{}'::jsonb) AS settings
 FROM merchant_embed_sites es JOIN businesses b ON b.id=es.business_id WHERE es.id=$1`, job.SiteID); err != nil {
		return retry(err)
	}
	link := base + "/portal/" + site.PublicID + "#token=" + token
	rendered, err := emailrender.AccessLink(ctx, s.cfg, "portal-link", billing.EmailBrand(s.cfg, site.Business, site.Settings), job.Recipient, link, linkMinutes)
	if err != nil {
		return retry(err)
	}
	if ctx.Err() != nil {
		return delivery.Release(ctx, s.db, spec, job.ID, job.Attempts)
	}
	status, err := delivery.Send(ctx, s.cfg, fmt.Sprintf("portal-%s.html", job.ID), mailer.Message{
		To: job.Recipient, Subject: rendered.Subject, HTML: rendered.HTML, Text: rendered.Text,
		MessageID: "portal-" + job.ID, FromName: delivery.SenderName(s.cfg, site.Business),
	})
	if err != nil {
		return retry(err)
	}
	return delivery.Finish(ctx, s.db, spec, job.ID, job.Attempts, status)
}
