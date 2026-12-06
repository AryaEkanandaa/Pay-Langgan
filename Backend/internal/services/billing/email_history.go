package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"pay-langgan/internal/models"
	audit "pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/services/publiclink"
	"pay-langgan/internal/utils"
	"strings"
	"time"
)

type CustomerEmailLog struct {
	ID           string     `db:"id" json:"id"`
	Source       string     `db:"source" json:"source"`
	Kind         string     `db:"kind" json:"kind"`
	InvoiceID    *string    `db:"invoice_id" json:"invoice_id"`
	CustomerName string     `db:"customer_name" json:"customer_name"`
	Recipient    string     `db:"recipient" json:"recipient"`
	Status       string     `db:"status" json:"status"`
	Attempts     int        `db:"attempts" json:"attempts"`
	LastError    *string    `db:"last_error" json:"last_error,omitempty"`
	CreatedAt    time.Time  `db:"created_at" json:"created_at"`
	SentAt       *time.Time `db:"sent_at" json:"sent_at,omitempty"`
}

// emailHistoryRows lists the emails of one business. source is "invoice"
// for invoice emails and "checkout" for the other events, as before the two
// queues shared email_deliveries; the dashboard sends it back on retry.
const emailHistoryRows = `SELECT id,CASE WHEN event_type='invoice_issued' THEN 'invoice' ELSE 'checkout' END source,event_type kind,invoice_id,customer_name,recipient,status,attempts,last_error,created_at,sent_at FROM email_deliveries WHERE business_id=$1`

func (s *InvoiceService) CustomerEmailHistory(ctx context.Context, business, status, kind, search string, page int) ([]CustomerEmailLog, int, error) {
	if page < 1 {
		page = 1
	}
	if page > 100000 {
		return nil, 0, utils.ErrBadRequest
	}
	if status != "" && !strings.Contains("|queued|sending|sent|previewed|failed|cancelled|", "|"+status+"|") {
		return nil, 0, utils.ErrBadRequest
	}
	if kind != "" && !strings.Contains("|invoice_issued|payment_succeeded|payment_failed|trial_started|trial_ending|invoice_due|", "|"+kind+"|") {
		return nil, 0, utils.ErrBadRequest
	}
	filter := ` FROM (` + emailHistoryRows + `) e WHERE ($2='' OR status=$2) AND ($3='' OR kind=$3) AND ($4='' OR recipient ILIKE '%'||$4||'%' OR customer_name ILIKE '%'||$4||'%')`
	args := []interface{}{business, status, kind, strings.TrimSpace(search)}
	var total int
	if err := s.db.GetContext(ctx, &total, `SELECT COUNT(*)`+filter, args...); err != nil {
		return nil, 0, err
	}
	result := []CustomerEmailLog{}
	err := s.db.SelectContext(ctx, &result, `SELECT *`+filter+` ORDER BY created_at DESC,source,id DESC LIMIT 20 OFFSET $5`, append(args, (page-1)*20)...)
	return result, total, err
}

// emailSource is the condition that keeps a history action on the rows of
// one source, so an id is only found with the source it was listed under.
func emailSource(source string) (string, error) {
	if source == "invoice" {
		return "event_type='invoice_issued'", nil
	}
	if source == "checkout" {
		return "event_type<>'invoice_issued'", nil
	}
	return "", utils.ErrBadRequest
}

// RetryCustomerEmail requeues one failed email and records who asked.
func (s *InvoiceService) RetryCustomerEmail(ctx context.Context, business, source string, id string, actorID string) error {
	scope, err := emailSource(source)
	if err != nil {
		return err
	}
	nonce, err := publiclink.NewNonce()
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// The link keeps working across a retry while it is valid.
	result, err := tx.ExecContext(ctx, `UPDATE email_deliveries SET status='queued',attempts=0,last_error=NULL,next_attempt_at=NOW(),`+keepLinkSQL("email_deliveries", "TRUE", "$3::bytea")+`,expires_at=NOW()+INTERVAL '90 days',rendered_subject=NULL,rendered_html=NULL WHERE id=$1 AND business_id=$2 AND `+scope+` AND (status='failed' OR (status='cancelled' AND last_error='recipient_suppressed'))`, id, business, nonce)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("%w: hanya email gagal yang dapat dicoba ulang", utils.ErrConflict)
	}
	entry := audit.Entry(business, actorID, "retry_customer_email", "email", id, nil, models.JSONMap{"source": source})
	if err = audit.Record(ctx, tx, entry); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *InvoiceService) CustomerEmailPreview(ctx context.Context, business, source string, id string) (string, string, error) {
	scope, err := emailSource(source)
	if err != nil {
		return "", "", err
	}
	var subject, body sql.NullString
	var sent bool
	err = s.db.QueryRowContext(ctx, `SELECT rendered_subject,rendered_html,sent_at IS NOT NULL FROM email_deliveries WHERE id=$1 AND business_id=$2 AND `+scope, id, business).Scan(&subject, &body, &sent)
	if err == sql.ErrNoRows {
		return "", "", utils.ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	if !body.Valid && sent {
		// The retention job clears sent bodies after 90 days.
		return "", "", fmt.Errorf("%w: isi email ini tidak lagi tersimpan; isi email yang sudah dikirim dihapus otomatis setelah 90 hari", utils.ErrConflict)
	}
	if !body.Valid {
		return "", "", fmt.Errorf("%w: preview tersedia setelah email diproses", utils.ErrConflict)
	}
	// New rows are stored masked; this also covers rows rendered before.
	return subject.String, publiclink.Mask(body.String), nil
}

// LiftSuppression allows email again to the recipient of one delivery after
// a permanent bounce or a manual block (for example once the customer fixed
// their mailbox). Complaints are never lifted by a business.
func (s *InvoiceService) LiftSuppression(ctx context.Context, business, source, id, actorID string) error {
	scope, err := emailSource(source)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var recipient string
	err = tx.GetContext(ctx, &recipient, `SELECT recipient FROM email_deliveries WHERE id=$1 AND business_id=$2 AND `+scope, id, business)
	if errors.Is(err, sql.ErrNoRows) {
		return utils.ErrNotFound
	}
	if err != nil {
		return err
	}
	var reason string
	err = tx.GetContext(ctx, &reason, `DELETE FROM email_suppressions WHERE email=lower(btrim($1)) AND reason IN ('bounce','manual') RETURNING reason`, recipient)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: alamat tidak sedang diblokir atau diblokir karena laporan spam", utils.ErrConflict)
	}
	if err != nil {
		return err
	}
	entry := audit.Entry(business, actorID, "remove_email_suppression", "email", id, models.JSONMap{"email": recipient, "reason": reason}, nil)
	if err = audit.Record(ctx, tx, entry); err != nil {
		return err
	}
	return tx.Commit()
}
