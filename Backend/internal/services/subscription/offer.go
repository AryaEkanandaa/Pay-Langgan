package subscription

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/catalog"
	"pay-langgan/internal/utils"
)

// planOffer is what a plan can be sold with: the add-ons attached to its
// product and not archived.
type planOffer struct {
	addOns map[string]models.ProductAddOn
	order  []models.ProductAddOn
}

type selecter interface {
	Select(dest interface{}, query string, args ...interface{}) error
	Get(dest interface{}, query string, args ...interface{}) error
}

// loadPlanOffer refuses archived plans and plans of archived products: they
// stay on existing subscriptions but cannot start new ones. Plans not
// approved by an admin (new ones from sales) cannot be sold at all.
func loadPlanOffer(q selecter, addOnRepo *catalog.AddOnRepository, plan *models.Plan, businessID string) (*planOffer, error) {
	var productArchived bool
	err := q.Get(&productArchived, `SELECT pr.archived_at IS NOT NULL FROM products pr WHERE pr.id = $1`, plan.ProductID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, utils.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find product: %w", err)
	}
	if plan.ArchivedAt != nil || productArchived {
		return nil, fmt.Errorf("%w: plan ini sudah diarsipkan dan tidak bisa dipakai untuk langganan baru", utils.ErrBadRequest)
	}
	if plan.ApprovalStatus != models.ApprovalApproved {
		return nil, fmt.Errorf("%w: plan ini belum disetujui admin dan tidak bisa dipakai untuk langganan", utils.ErrBadRequest)
	}
	items, err := addOnRepo.FindForProduct(q, plan.ProductID, businessID)
	if err != nil {
		return nil, err
	}
	offer := &planOffer{addOns: map[string]models.ProductAddOn{}, order: items}
	for _, item := range items {
		offer.addOns[item.ID] = item
	}
	return offer, nil
}

// resolve checks the chosen add-ons against the offer and adds every
// mandatory add-on of the plan's cycle that was not chosen, with quantity 1.
func (o *planOffer) resolve(chosen []models.CreateSubAddOnItem, cycle string) ([]models.CreateSubAddOnItem, error) {
	seen := map[string]bool{}
	result := make([]models.CreateSubAddOnItem, 0, len(chosen))
	for _, item := range chosen {
		if !utils.IsID(item.AddOnID) || item.Quantity < 1 || seen[item.AddOnID] {
			return nil, fmt.Errorf("%w: pilihan atau jumlah add-on tidak valid", utils.ErrBadRequest)
		}
		seen[item.AddOnID] = true
		addOn, ok := o.addOns[item.AddOnID]
		if !ok {
			return nil, fmt.Errorf("%w: add-on tidak tersedia untuk produk plan ini", utils.ErrBadRequest)
		}
		if addOn.BillingCycle != cycle {
			return nil, fmt.Errorf("%w: siklus tagihan add-on %s harus sama dengan plan", utils.ErrBadRequest, addOn.Name)
		}
		result = append(result, item)
	}
	for _, addOn := range o.order {
		if addOn.Attachment == models.AttachmentMandatory && addOn.BillingCycle == cycle && !seen[addOn.ID] {
			result = append(result, models.CreateSubAddOnItem{AddOnID: addOn.ID, Quantity: 1})
		}
	}
	return result, nil
}

var _ selecter = (*sqlx.Tx)(nil)
