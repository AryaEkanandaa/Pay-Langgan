package billing

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jmoiron/sqlx"
	"net/mail"
	"pay-langgan/internal/models"
	audit "pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/services/publiclink"
	"pay-langgan/internal/utils"
	"time"
)

type InvoiceEmailStatus struct {
	Status    string     `db:"status" json:"status"`
	Recipient string     `db:"recipient" json:"recipient"`
	Attempts  int        `db:"attempts" json:"attempts"`
	LastError *string    `db:"last_error" json:"last_error"`
	SentAt    *time.Time `db:"sent_at" json:"sent_at"`
}

// Automatic jobs are created in the invoice transaction, after its line items.
// Existing invoices are never bulk-mailed when a business enables this option.
func queueInvoiceEmail(ctx context.Context, tx *sqlx.Tx, invoiceID string, manual bool) error {
	var owner struct {
		BusinessID   string          `db:"business_id"`
		BusinessName string          `db:"business_name"`
		CustomerName string          `db:"customer_name"`
		Recipient    string          `db:"recipient"`
		Settings     json.RawMessage `db:"settings"`
	}
	err := tx.GetContext(ctx, &owner, `SELECT c.business_id,b.name business_name,c.name customer_name,COALESCE(c.email,'') recipient,COALESCE(b.meta->'invoice','{}'::jsonb) settings FROM invoices i JOIN subscriptions s ON s.id=i.subscription_id JOIN customers c ON c.id=s.customer_id JOIN businesses b ON b.id=c.business_id WHERE i.id=$1`, invoiceID)
	if err != nil {
		return err
	}
	var options struct {
		AutoSend bool `json:"auto_send"`
	}
	_ = json.Unmarshal(owner.Settings, &options)
	if !manual && !options.AutoSend {
		return nil
	}
	address, err := mail.ParseAddress(owner.Recipient)
	if err != nil || address.Address != owner.Recipient {
		if manual {
			return fmt.Errorf("%w: email pelanggan belum diisi atau tidak valid", utils.ErrBadRequest)
		}
		return nil
	}
	nonce, err := publiclink.NewNonce()
	if err != nil {
		return err
	}
	// A requeue keeps the link the customer may already have while it is
	// valid and goes to the same address. Otherwise it gets a new nonce; the
	// worker writes the new hash when it renders the email.
	_, err = tx.ExecContext(ctx, `INSERT INTO email_deliveries(event_type,invoice_id,subscription_id,business_id,business_name,customer_name,recipient,settings,token_nonce)
 SELECT 'invoice_issued',i.id,i.subscription_id,$2::uuid,$3::text,$4::text,$5::text,$6::jsonb,$7::bytea FROM invoices i WHERE i.id=$1::uuid
 ON CONFLICT(event_type,invoice_id) DO UPDATE SET status='queued',attempts=0,last_error=NULL,rendered_subject=NULL,rendered_html=NULL,next_attempt_at=NOW(),
 business_name=EXCLUDED.business_name,customer_name=EXCLUDED.customer_name,recipient=EXCLUDED.recipient,settings=EXCLUDED.settings,
 `+keepLinkSQL("email_deliveries", "email_deliveries.recipient=EXCLUDED.recipient", "EXCLUDED.token_nonce")+`,expires_at=NOW()+INTERVAL '90 days'
 WHERE email_deliveries.status IN ('failed','previewed','cancelled')`, invoiceID, owner.BusinessID, owner.BusinessName, owner.CustomerName, owner.Recipient, string(owner.Settings), nonce)
	return err
}

// keepLinkSQL is the SET list that keeps a row's link (nonce and hash) when
// it has a nonce, has not expired and same holds; otherwise it switches to
// newNonce and clears the hash (and any legacy plaintext token).
func keepLinkSQL(table, same, newNonce string) string {
	keep := table + ".token_nonce IS NOT NULL AND " + table + ".expires_at>NOW() AND " + same
	return "token_nonce=CASE WHEN " + keep + " THEN " + table + ".token_nonce ELSE " + newNonce + " END," +
		"public_token_hash=CASE WHEN " + keep + " THEN " + table + ".public_token_hash ELSE NULL END," +
		"public_token=NULL"
}

// QueueEmail (re)queues the invoice email of a pending invoice. actorID is
// the user who asked for it and is recorded in the audit log.
func (s *InvoiceService) QueueEmail(ctx context.Context, id string, businessID string, actorID string) (*InvoiceEmailStatus, error) {
	inv, err := s.GetDetail(id, businessID)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Ownership was checked by GetDetail. Serialize requests for the same
	// invoice and protect against duplicate clicks.
	var status string
	if err = tx.GetContext(ctx, &status, `SELECT status FROM invoices WHERE id=$1 FOR UPDATE`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, utils.ErrNotFound
		}
		return nil, err
	}
	if status != "pending" {
		return nil, ErrInvoiceNotPending
	}
	if err = queueInvoiceEmail(ctx, tx, id, true); err != nil {
		return nil, err
	}
	if err = audit.Record(ctx, tx, audit.Entry(businessID, actorID, "queue_invoice_email", "invoice", id, nil, models.JSONMap{"number": inv.InvoiceNumber})); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return s.EmailStatus(ctx, id, businessID)
}
func (s *InvoiceService) EmailStatus(ctx context.Context, id string, businessID string) (*InvoiceEmailStatus, error) {
	if _, err := s.GetDetail(id, businessID); err != nil {
		return nil, err
	}
	var result InvoiceEmailStatus
	rows, err := s.db.QueryxContext(ctx, `SELECT status,recipient,attempts,last_error,sent_at FROM email_deliveries WHERE event_type='invoice_issued' AND invoice_id=$1 AND business_id=$2`, id, businessID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, nil
	}
	if err = rows.StructScan(&result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *InvoiceService) PublicEmailInvoice(ctx context.Context, token string) (string, string, json.RawMessage, error) {
	if len(token) != 43 {
		return "", "", nil, utils.ErrNotFound
	}
	hash := publiclink.Hash(token)
	var id string
	var businessID string
	var settings json.RawMessage
	err := s.db.QueryRowContext(ctx, `SELECT invoice_id,business_id,settings FROM email_deliveries WHERE public_token_hash=$1 AND expires_at>NOW()
 AND event_type IN ('invoice_issued','payment_succeeded','invoice_due','payment_failed')`, hash).Scan(&id, &businessID, &settings)
	if err != nil {
		return "", "", nil, utils.ErrNotFound
	}
	return id, businessID, settings, nil
}

func (s *InvoiceService) EmailSettings(ctx context.Context, businessID string, name *string, raw *json.RawMessage) error {
	return s.db.QueryRowContext(ctx, `SELECT name,COALESCE(meta->'invoice','{}'::jsonb) FROM businesses WHERE id=$1`, businessID).Scan(name, raw)
}

// Preview the queued/sent snapshot, not a business appearance edited afterwards.
func (s *InvoiceService) EmailPreviewSettings(ctx context.Context, id string, businessID string, name, customer *string, raw *json.RawMessage) error {
	err := s.db.QueryRowContext(ctx, `SELECT business_name,customer_name,settings FROM email_deliveries WHERE event_type='invoice_issued' AND invoice_id=$1 AND business_id=$2`, id, businessID).Scan(name, customer, raw)
	if err == sql.ErrNoRows {
		return s.EmailSettings(ctx, businessID, name, raw)
	}
	return err
}
