package catalog

import (
	"encoding/json"
	"errors"

	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/repositories/pricing"
)

// ErrRejected means an admin rejected the new plan or add-on; it can only be deleted.
var ErrRejected = errors.New("Item ini ditolak admin dan tidak bisa diubah. Hapus lalu buat yang baru.")

// newItemRequest builds the approval request of a new, pending item and the
// step that files it once the item has its ID.
func newItemRequest(businessID, entityType, label string, values interface{}, actorID string) (*models.PricingApproval, func(q audit.Execer, id string) error, error) {
	after, err := json.Marshal(values)
	if err != nil {
		return nil, nil, err
	}
	approval := &models.PricingApproval{
		BusinessID: businessID,
		EntityType: entityType,
		Change:     models.PricingChange{Kind: models.PricingChangeCreate, Label: label, After: after},
	}
	if actorID != "" {
		approval.RequestedBy = &actorID
	}
	return approval, func(q audit.Execer, id string) error {
		approval.EntityID = &id
		return pricing.Insert(q, approval)
	}, nil
}
