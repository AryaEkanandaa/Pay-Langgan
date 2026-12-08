package platformbilling

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"pay-langgan/internal/models"
	"pay-langgan/internal/utils"
)

// Seller is who bills platform invoices: PayLanggan's name and its invoice
// settings, shaped like a business (name and meta.invoice) so the business
// invoice print and settings page are reused as they are.
type Seller struct {
	Name string         `json:"name"`
	Meta models.JSONMap `json:"meta"`
}

// LoadSeller reads the single platform_settings row.
func LoadSeller(ctx context.Context, db sqlx.QueryerContext) (*Seller, error) {
	var row struct {
		Name    string          `db:"seller_name"`
		Invoice json.RawMessage `db:"invoice"`
	}
	if err := sqlx.GetContext(ctx, db, &row, `SELECT seller_name,invoice FROM platform_settings`); err != nil {
		return nil, err
	}
	invoice := map[string]interface{}{}
	if err := json.Unmarshal(row.Invoice, &invoice); err != nil {
		return nil, err
	}
	return &Seller{Name: row.Name, Meta: models.JSONMap{"invoice": invoice}}, nil
}

// DocumentInvoice is a platform invoice with what its printed copy shows.
// The buyer's address and NPWP come from the business's own invoice settings.
type DocumentInvoice struct {
	ID              string     `db:"id" json:"id"`
	Amount          int64      `db:"amount" json:"amount"`
	Status          string     `db:"status" json:"status"`
	PeriodStart     time.Time  `db:"period_start" json:"period_start"`
	PeriodEnd       time.Time  `db:"period_end" json:"period_end"`
	DueDate         time.Time  `db:"due_date" json:"due_date"`
	PaidAt          *time.Time `db:"paid_at" json:"paid_at"`
	CreatedAt       time.Time  `db:"created_at" json:"created_at"`
	PlanName        string     `db:"plan_name" json:"plan_name"`
	BusinessName    string     `db:"business_name" json:"business_name"`
	BusinessEmail   string     `db:"business_email" json:"business_email"`
	BusinessAddress string     `db:"business_address" json:"business_address"`
	BusinessTaxID   string     `db:"business_tax_id" json:"business_tax_id"`
}

// InvoiceDocument is everything needed to print one platform invoice.
type InvoiceDocument struct {
	Seller  *Seller          `json:"seller"`
	Invoice *DocumentInvoice `json:"invoice"`
}

// LoadInvoiceDocument reads one platform invoice for printing. A non-empty
// businessID limits it to that business (the business dashboard); the Super
// Admin console passes "".
func LoadInvoiceDocument(ctx context.Context, db sqlx.QueryerContext, businessID, invoiceID string) (*InvoiceDocument, error) {
	if !utils.IsID(invoiceID) || (businessID != "" && !utils.IsID(businessID)) {
		return nil, utils.ErrNotFound
	}
	var inv DocumentInvoice
	err := sqlx.GetContext(ctx, db, &inv, `SELECT i.id,i.amount,i.status,i.period_start,i.period_end,i.due_date,i.paid_at,i.created_at,
 COALESCE(p.name,'PayLanggan') AS plan_name,b.name AS business_name,
 COALESCE(b.meta->'invoice'->>'address','') AS business_address,
 COALESCE(b.meta->'invoice'->>'tax_id','') AS business_tax_id,
 COALESCE((SELECT lower(u.email) FROM users u WHERE u.business_id=b.id AND u.role='admin' AND u.deactivated_at IS NULL
  ORDER BY u.created_at,u.id LIMIT 1),'') AS business_email
 FROM platform_invoices i JOIN businesses b ON b.id=i.business_id LEFT JOIN platform_plans p ON p.id=i.plan_id
 WHERE i.id=$1 AND ($2='' OR i.business_id::text=$2)`, invoiceID, businessID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, utils.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	seller, err := LoadSeller(ctx, db)
	if err != nil {
		return nil, err
	}
	return &InvoiceDocument{Seller: seller, Invoice: &inv}, nil
}

// InvoiceDocument reads one of the business's own platform invoices for printing.
func (s *Service) InvoiceDocument(ctx context.Context, businessID, invoiceID string) (*InvoiceDocument, error) {
	if businessID == "" {
		return nil, utils.ErrNotFound
	}
	return LoadInvoiceDocument(ctx, s.db, businessID, invoiceID)
}
