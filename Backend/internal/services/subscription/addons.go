package subscription

import (
	"fmt"

	"pay-langgan/internal/models"
	"pay-langgan/internal/utils"
)

func (s *SubscriptionService) AddAddOn(id string, businessID string, userID string, addOnID string, quantity int) (*models.SubscriptionDetailResponse, error) {
	if !utils.IsID(addOnID) || quantity < 1 {
		return nil, utils.ErrBadRequest
	}

	tx, err := s.db.Beginx()
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()
	sub, err := s.subRepo.LockByIDAndBusinessID(tx, id, businessID)
	if err != nil {
		return nil, fmt.Errorf("find subscription: %w", err)
	}
	if sub == nil {
		return nil, utils.ErrNotFound
	}

	addOn, err := s.addOnRepo.FindByIDAndBusinessID(addOnID, businessID)
	if err != nil {
		return nil, fmt.Errorf("find add-on: %w", err)
	}
	if addOn == nil {
		return nil, utils.ErrNotFound
	}

	if sub.BillingCycle != nil && addOn.BillingCycle != *sub.BillingCycle {
		return nil, fmt.Errorf("%w: siklus tagihan add-on harus sama dengan langganan", utils.ErrBadRequest)
	}
	// Only add-ons attached to the subscription's product (and not archived) can be added.
	plan, err := s.planRepo.FindByIDAndBusinessID(sub.PlanID, businessID)
	if err != nil {
		return nil, fmt.Errorf("find plan: %w", err)
	}
	if plan == nil {
		return nil, utils.ErrNotFound
	}
	offered, err := s.addOnRepo.FindForProduct(tx, plan.ProductID, businessID)
	if err != nil {
		return nil, err
	}
	available := false
	for _, item := range offered {
		available = available || item.ID == addOn.ID
	}
	if !available {
		return nil, fmt.Errorf("%w: add-on tidak tersedia untuk produk langganan ini", utils.ErrBadRequest)
	}

	item := &models.SubscriptionAddOn{
		SubscriptionID: sub.ID,
		AddOnID:        addOnID,
		Quantity:       quantity,
	}
	if err := s.subAddOnRepo.Upsert(tx, item); err != nil {
		return nil, fmt.Errorf("upsert add-on: %w", err)
	}

	label, err := subscriptionAuditLabel(tx, sub.ID)
	if err != nil {
		return nil, err
	}
	entityID := fmt.Sprintf("%s", sub.ID)
	auditLog := &models.AuditLog{
		BusinessID: businessID,
		UserID:     &userID,
		Action:     "add_subscription_add_on",
		EntityType: "subscription",
		EntityID:   &entityID,
		NewValue:   label,
	}
	if err := s.auditLogRepo.Create(tx, auditLog); err != nil {
		return nil, fmt.Errorf("create audit log: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}

	return s.buildDetailResponse(sub, businessID)
}

func (s *SubscriptionService) RemoveAddOn(id string, businessID string, userID string, addOnID string) (*models.SubscriptionDetailResponse, error) {
	tx, err := s.db.Beginx()
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()
	sub, err := s.subRepo.LockByIDAndBusinessID(tx, id, businessID)
	if err != nil {
		return nil, fmt.Errorf("find subscription: %w", err)
	}
	if sub == nil {
		return nil, utils.ErrNotFound
	}

	removed, err := s.subAddOnRepo.DeleteBySubscriptionIDAndAddOnID(tx, sub.ID, addOnID)
	if err != nil {
		return nil, fmt.Errorf("delete add-on link: %w", err)
	}
	if !removed {
		return nil, utils.ErrNotFound
	}

	label, err := subscriptionAuditLabel(tx, sub.ID)
	if err != nil {
		return nil, err
	}
	entityID := fmt.Sprintf("%s", sub.ID)
	auditLog := &models.AuditLog{
		BusinessID: businessID,
		UserID:     &userID,
		Action:     "remove_subscription_add_on",
		EntityType: "subscription",
		EntityID:   &entityID,
		NewValue:   label,
	}
	if err := s.auditLogRepo.Create(tx, auditLog); err != nil {
		return nil, fmt.Errorf("create audit log: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}

	return s.buildDetailResponse(sub, businessID)
}
