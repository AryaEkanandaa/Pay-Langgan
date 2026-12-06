package billing

import (
	"context"
	"fmt"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/repositories/billing"
	"pay-langgan/internal/utils"
)

// Why an invoice cannot be marked paid by hand. Each is a utils.ErrConflict
// whose text is shown to the dashboard user.
var (
	ErrInvoicePaid      = fmt.Errorf("%w: Invoice ini sudah lunas.", utils.ErrConflict)
	ErrInvoiceCancelled = fmt.Errorf("%w: Invoice ini sudah dibatalkan.", utils.ErrConflict)
	// A checkout session or an autopay charge is with the payment gateway:
	// marking the invoice paid now could charge the customer twice.
	ErrPaymentInProgress = fmt.Errorf("%w: Pembayaran invoice ini sedang diproses payment gateway. Tunggu hasilnya sebelum menandai lunas manual, agar pelanggan tidak membayar dua kali.", utils.ErrConflict)
	// An autopay charge whose result is unknown (timeout, gateway error).
	ErrPaymentUnderReview = fmt.Errorf("%w: Status pembayaran autopay invoice ini belum pasti. Periksa di dashboard payment gateway sebelum menandai lunas manual.", utils.ErrConflict)
)

type InvoiceService struct {
	db   *database.DB
	repo *billing.InvoiceRepository
}

func NewInvoiceService(db *database.DB, repo *billing.InvoiceRepository) *InvoiceService {
	return &InvoiceService{db: db, repo: repo}
}

func (s *InvoiceService) List(businessID string, page, limit int, status, search string) ([]models.InvoiceListItem, int, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	return s.repo.FindAllByBusinessID(businessID, page, limit, status, search)
}

func (s *InvoiceService) GetDetail(id string, businessID string) (*models.InvoiceDetailResponse, error) {
	invoice, err := s.repo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if invoice == nil {
		return nil, utils.ErrNotFound
	}

	items, err := s.repo.FindItems(id)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []models.InvoiceItemResponse{}
	}
	payment, err := s.repo.FindLatestPayment(id)
	if err != nil {
		return nil, err
	}

	return &models.InvoiceDetailResponse{InvoiceListItem: *invoice, Items: items, Payment: payment}, nil
}

// whyNotPayable explains a refused manual payment: the invoice is settled, or
// a gateway payment is under way (or uncertain).
func (s *InvoiceService) whyNotPayable(tx interface {
	Get(dest interface{}, query string, args ...interface{}) error
}, id, status string) error {
	switch status {
	case "paid":
		return ErrInvoicePaid
	case "cancelled":
		return ErrInvoiceCancelled
	}
	var review bool
	if err := tx.Get(&review, `SELECT EXISTS(SELECT 1 FROM autopay_charges WHERE invoice_id=$1 AND status='review_required')`, id); err != nil {
		return fmt.Errorf("read autopay charge: %w", err)
	}
	if review {
		return ErrPaymentUnderReview
	}
	return ErrPaymentInProgress
}

func (s *InvoiceService) MarkPaid(id string, businessID string, actorID string) (*models.InvoiceDetailResponse, error) {
	tx, err := s.db.Beginx()
	if err != nil {
		return nil, fmt.Errorf("begin mark invoice paid transaction: %w", err)
	}
	defer tx.Rollback()

	_, updated, err := s.repo.MarkPaid(tx, id, businessID)
	if err != nil {
		return nil, err
	}
	if !updated {
		invoice, findErr := s.repo.FindByIDAndBusinessID(id, businessID)
		if findErr != nil {
			return nil, findErr
		}
		if invoice == nil {
			return nil, utils.ErrNotFound
		}
		return nil, s.whyNotPayable(tx, id, invoice.Status)
	}
	if err := ActivatePaidSubscription(context.Background(), tx, id); err != nil {
		return nil, err
	}
	if err := QueuePaymentConfirmation(context.Background(), tx, id); err != nil {
		return nil, err
	}
	var number string
	if err := tx.Get(&number, `SELECT invoice_number FROM invoices WHERE id=$1`, id); err != nil {
		return nil, fmt.Errorf("read invoice number: %w", err)
	}
	if err := audit.Record(context.Background(), tx, audit.Entry(businessID, actorID, "mark_invoice_paid", "invoice", id,
		nil, models.JSONMap{"number": number, "status": "paid"})); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit mark invoice paid transaction: %w", err)
	}

	return s.GetDetail(id, businessID)
}
