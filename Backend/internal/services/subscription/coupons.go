package subscription

import (
	"fmt"
	"strings"
	"time"

	"pay-langgan/internal/models"
	"pay-langgan/internal/utils"
)

func (s *SubscriptionService) ApplyCoupon(id string, businessID string, userID string, couponCode string) (*models.SubscriptionDetailResponse, error) {
	couponCode = strings.TrimSpace(couponCode)
	if couponCode == "" {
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

	coup, err := s.couponRepo.FindByCode(businessID, couponCode)
	if err != nil {
		return nil, fmt.Errorf("find coupon: %w", err)
	}
	if coup == nil {
		return nil, fmt.Errorf("coupon %s not found", couponCode)
	}

	if coup.ExpiresAt != nil && coup.ExpiresAt.Before(time.Now()) {
		return nil, fmt.Errorf("coupon has expired")
	}
	if coup.MaxUsage != nil && coup.UsedCount >= *coup.MaxUsage {
		return nil, fmt.Errorf("coupon usage limit exceeded")
	}

	exists, err := s.subCpnRepo.ExistsBySubscriptionIDAndCouponID(sub.ID, coup.ID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, utils.ErrConflict
	}

	subCpn := &models.SubscriptionCoupon{
		SubscriptionID: sub.ID,
		CouponID:       coup.ID,
	}
	if err := s.subCpnRepo.Apply(tx, subCpn); err != nil {
		return nil, fmt.Errorf("apply coupon: %w", err)
	}

	if err := s.couponRepo.IncrementUsageTx(tx, coup.ID, businessID); err != nil {
		return nil, fmt.Errorf("update coupon usage: %w", err)
	}

	label, err := subscriptionAuditLabel(tx, sub.ID)
	if err != nil {
		return nil, err
	}
	entityID := fmt.Sprintf("%s", sub.ID)
	auditLog := &models.AuditLog{
		BusinessID: businessID,
		UserID:     &userID,
		Action:     "apply_subscription_coupon",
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

func (s *SubscriptionService) RemoveCoupon(id string, businessID string, userID string, couponID string) (*models.SubscriptionDetailResponse, error) {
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

	coup, err := s.couponRepo.FindByIDAndBusinessID(couponID, businessID)
	if err != nil {
		return nil, fmt.Errorf("find coupon: %w", err)
	}
	if coup == nil {
		return nil, utils.ErrNotFound
	}

	removed, err := s.subCpnRepo.RemoveBySubscriptionIDAndCouponID(tx, sub.ID, couponID)
	if err != nil {
		return nil, fmt.Errorf("remove coupon link: %w", err)
	}
	if !removed {
		return nil, utils.ErrNotFound
	}

	if err := s.couponRepo.DecrementUsageTx(tx, coup.ID, businessID); err != nil {
		return nil, fmt.Errorf("update coupon usage: %w", err)
	}

	label, err := subscriptionAuditLabel(tx, sub.ID)
	if err != nil {
		return nil, err
	}
	entityID := fmt.Sprintf("%s", sub.ID)
	auditLog := &models.AuditLog{
		BusinessID: businessID,
		UserID:     &userID,
		Action:     "remove_subscription_coupon",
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
