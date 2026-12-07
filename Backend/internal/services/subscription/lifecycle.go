package subscription

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	pricingrepo "pay-langgan/internal/repositories/pricing"
	subrepo "pay-langgan/internal/repositories/subscription"
	"pay-langgan/internal/utils"
)

func (s *SubscriptionService) Cancel(id string, businessID string, userID string, reason string) (*models.SubscriptionDetailResponse, error) {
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

	if !models.SubscriptionCancellable(sub.Status) {
		return nil, fmt.Errorf("langganan berstatus %s tidak bisa dibatalkan", statusLabel(sub.Status))
	}

	// Unpaid invoices end with the subscription; refused while a payment
	// for one of them is still in progress.
	voided, err := subrepo.VoidOpenInvoices(context.Background(), tx, sub.ID, sub.Status == "pending")
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	sub.Status = "cancelled"
	sub.EndDate = &now
	if sub.Meta == nil {
		sub.Meta = make(models.JSONMap)
	}
	if reason != "" {
		sub.Meta["cancel_reason"] = reason
	}

	if err := s.subRepo.UpdateStatus(tx, sub); err != nil {
		return nil, fmt.Errorf("update status: %w", err)
	}

	label, err := subscriptionAuditLabel(tx, sub.ID)
	if err != nil {
		return nil, err
	}
	if len(voided) > 0 {
		label["cancelled_invoices"] = voided
	}
	entityID := fmt.Sprintf("%s", sub.ID)
	auditLog := &models.AuditLog{
		BusinessID: businessID,
		UserID:     &userID,
		Action:     "cancel_subscription",
		EntityType: "subscription",
		EntityID:   &entityID,
		NewValue:   label,
	}
	if err := s.auditLogRepo.Create(tx, auditLog); err != nil {
		return nil, fmt.Errorf("create audit log: %w", err)
	}
	// A cancellation sales asked for is done by this one.
	if err := pricingrepo.CloseCancelRequests(tx, businessID, sub.ID, userID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}

	return s.buildDetailResponse(sub, businessID)
}

// ErrCancelPending means the subscription already has a cancellation waiting
// for an admin.
var ErrCancelPending = errors.New("Pembatalan langganan ini sudah menunggu persetujuan admin.")

// RequestCancel files a cancellation by sales for an admin to approve; the
// subscription keeps running until then. The detail reports the open request.
func (s *SubscriptionService) RequestCancel(id string, businessID string, reason string, actorID string) (*models.SubscriptionDetailResponse, error) {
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
	if !models.SubscriptionCancellable(sub.Status) {
		return nil, fmt.Errorf("langganan berstatus %s tidak bisa dibatalkan", statusLabel(sub.Status))
	}
	label, err := subscriptionAuditLabel(tx, sub.ID)
	if err != nil {
		return nil, err
	}
	before, err := json.Marshal(models.SubscriptionCancel{Status: sub.Status})
	if err != nil {
		return nil, err
	}
	after, err := json.Marshal(models.SubscriptionCancel{Status: "cancelled", Reason: reason})
	if err != nil {
		return nil, err
	}
	request := &models.PricingApproval{
		BusinessID: businessID,
		EntityType: models.PricingEntitySubscription,
		EntityID:   &sub.ID,
		Change: models.PricingChange{
			Kind:   models.PricingChangeCancel,
			Label:  fmt.Sprintf("%v · %v", label["customer"], label["plan"]),
			Before: before,
			After:  after,
		},
		RequestedBy: &actorID,
	}
	if err = pricingrepo.Insert(tx, request); err != nil {
		if errors.Is(err, pricingrepo.ErrPending) {
			return nil, ErrCancelPending
		}
		return nil, err
	}
	label["approval_id"] = request.ID
	if reason != "" {
		label["reason"] = reason
	}
	entry := audit.Entry(businessID, actorID, "request_subscription_cancel", "subscription", sub.ID, nil, label)
	if err = audit.Record(context.Background(), tx, entry); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}
	return s.buildDetailResponse(sub, businessID)
}

func (s *SubscriptionService) Pause(id string, businessID string, userID string, reason string) (*models.SubscriptionDetailResponse, error) {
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

	if sub.Status != "active" {
		return nil, fmt.Errorf("langganan berstatus %s tidak bisa dijeda", statusLabel(sub.Status))
	}

	sub.Status = "paused"
	if sub.Meta == nil {
		sub.Meta = make(models.JSONMap)
	}
	if reason != "" {
		sub.Meta["pause_reason"] = reason
	}

	if err := s.subRepo.UpdateStatus(tx, sub); err != nil {
		return nil, fmt.Errorf("update status: %w", err)
	}

	label, err := subscriptionAuditLabel(tx, sub.ID)
	if err != nil {
		return nil, err
	}
	entityID := fmt.Sprintf("%s", sub.ID)
	auditLog := &models.AuditLog{
		BusinessID: businessID,
		UserID:     &userID,
		Action:     "pause_subscription",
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

func (s *SubscriptionService) Resume(id string, businessID string, userID string) (*models.SubscriptionDetailResponse, error) {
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

	if sub.Status != "paused" {
		return nil, fmt.Errorf("langganan berstatus %s tidak bisa dilanjutkan", statusLabel(sub.Status))
	}

	now := time.Now().UTC()
	sub.Status = "active"
	if sub.NextBillingDate == nil || sub.NextBillingDate.Before(now) {
		sub.NextBillingDate = &now
		if sub.BillingAnchor != nil {
			sub.BillingAnchor = &now
		}
	}

	if err := s.subRepo.UpdateStatus(tx, sub); err != nil {
		return nil, fmt.Errorf("update status: %w", err)
	}

	label, err := subscriptionAuditLabel(tx, sub.ID)
	if err != nil {
		return nil, err
	}
	entityID := fmt.Sprintf("%s", sub.ID)
	auditLog := &models.AuditLog{
		BusinessID: businessID,
		UserID:     &userID,
		Action:     "resume_subscription",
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

// statusLabel is the Indonesian word for a subscription status in error messages.
func statusLabel(status string) string {
	switch status {
	case "pending":
		return "menunggu pembayaran"
	case "trial":
		return "trial"
	case "active":
		return "aktif"
	case "paused":
		return "dijeda"
	case "cancelled":
		return "dibatalkan"
	default:
		return status
	}
}
