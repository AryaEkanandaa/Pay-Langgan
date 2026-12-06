// Package pricing routes money changes made by sales through an admin's
// approval. Admins change prices directly through the catalog and coupon
// services; this package is used for sales and for deciding requests.
package pricing

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	catalogrepo "pay-langgan/internal/repositories/catalog"
	couponrepo "pay-langgan/internal/repositories/coupon"
	pricingrepo "pay-langgan/internal/repositories/pricing"
	catalogsvc "pay-langgan/internal/services/catalog"
	couponsvc "pay-langgan/internal/services/coupon"
	"pay-langgan/internal/utils"
)

type ApprovalService struct {
	approvals  *pricingrepo.ApprovalRepository
	planRepo   *catalogrepo.PlanRepository
	addOnRepo  *catalogrepo.AddOnRepository
	couponRepo *couponrepo.CouponRepository
	plans      *catalogsvc.PlanService
	addOns     *catalogsvc.AddOnService
	coupons    *couponsvc.CouponService
}

func NewApprovalService(approvals *pricingrepo.ApprovalRepository, planRepo *catalogrepo.PlanRepository, addOnRepo *catalogrepo.AddOnRepository,
	couponRepo *couponrepo.CouponRepository, plans *catalogsvc.PlanService, addOns *catalogsvc.AddOnService, coupons *couponsvc.CouponService) *ApprovalService {
	return &ApprovalService{approvals: approvals, planRepo: planRepo, addOnRepo: addOnRepo, couponRepo: couponRepo, plans: plans, addOns: addOns, coupons: coupons}
}

// UserError is an error whose message is shown to the dashboard user as is.
// errors.Is matches its kind (utils.ErrConflict, utils.ErrBadRequest).
type UserError struct {
	Kind    error
	Message string
}

func (e *UserError) Error() string { return e.Message }
func (e *UserError) Unwrap() error { return e.Kind }

func userError(kind error, message string) error { return &UserError{Kind: kind, Message: message} }

// Message returns the text to show for err: a UserError's own message, or fallback.
func Message(err error, fallback string) string {
	var u *UserError
	if errors.As(err, &u) {
		return u.Message
	}
	return fallback
}

var (
	errPending = userError(utils.ErrConflict, "Sudah ada perubahan harga yang menunggu persetujuan admin untuk item ini.")
	errDecided = userError(utils.ErrConflict, "Pengajuan ini sudah diputuskan.")
	errStale   = userError(utils.ErrConflict, "Harga item sudah berubah sejak pengajuan dibuat. Tolak pengajuan ini lalu ajukan ulang.")
	errGone    = userError(utils.ErrConflict, "Item pengajuan ini sudah dihapus. Tolak pengajuan ini.")
	// The subscription was cancelled (or ended) another way meanwhile.
	errNotCancellable = userError(utils.ErrConflict, "Langganan ini sudah tidak bisa dibatalkan. Tolak pengajuan ini.")
	errNoDiff         = userError(utils.ErrBadRequest, "Tidak ada perubahan harga yang diajukan.")
	// The item itself still waits for approval (or was rejected): edit it directly.
	errNotApproved = userError(utils.ErrConflict, "Item ini belum disetujui; ubah itemnya langsung.")
)

func translate(err error) error {
	switch {
	case errors.Is(err, pricingrepo.ErrPending):
		return errPending
	case errors.Is(err, pricingrepo.ErrDecided):
		return errDecided
	case errors.Is(err, pricingrepo.ErrStale):
		return errStale
	case errors.Is(err, pricingrepo.ErrEntityGone):
		return errGone
	case errors.Is(err, pricingrepo.ErrNotCancellable):
		return errNotCancellable
	case errors.Is(err, sql.ErrNoRows):
		return utils.ErrNotFound
	}
	return err
}

// List returns the business's requests. status is pending, approved,
// rejected or empty for all.
func (s *ApprovalService) List(businessID, status string, page, limit int) ([]models.PricingApproval, int, error) {
	if status != "" && status != models.ApprovalPending && status != models.ApprovalApproved && status != models.ApprovalRejected {
		return nil, 0, userError(utils.ErrBadRequest, "Status tidak dikenal.")
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return s.approvals.List(businessID, status, page, limit)
}

// Approve applies a pending request.
func (s *ApprovalService) Approve(ctx context.Context, id, businessID, actorID string) (*models.PricingApproval, error) {
	return s.decide(ctx, id, businessID, true, actorID)
}

// Reject closes a pending request without changing the item. A rejected new
// coupon stays unusable.
func (s *ApprovalService) Reject(ctx context.Context, id, businessID, actorID string) (*models.PricingApproval, error) {
	return s.decide(ctx, id, businessID, false, actorID)
}

func (s *ApprovalService) decide(ctx context.Context, id, businessID string, approve bool, actorID string) (*models.PricingApproval, error) {
	if err := s.approvals.Decide(ctx, id, businessID, approve, actorID); err != nil {
		return nil, translate(err)
	}
	a, err := s.approvals.FindByID(id, businessID)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, utils.ErrNotFound
	}
	return a, nil
}

// Request files a request for new money values of an existing plan, add-on
// or approved coupon. After holds the item's full money values.
func (s *ApprovalService) Request(businessID string, req models.CreatePricingApprovalRequest, actorID string) (*models.PricingApproval, error) {
	if !utils.IsID(req.EntityID) || len(req.After) == 0 {
		return nil, userError(utils.ErrBadRequest, "entity_id dan after wajib diisi.")
	}
	switch req.EntityType {
	case models.PricingEntityPlan:
		plan, err := s.planRepo.FindByIDAndBusinessID(req.EntityID, businessID)
		if err != nil {
			return nil, err
		}
		if plan == nil {
			return nil, utils.ErrNotFound
		}
		if plan.ApprovalStatus != models.ApprovalApproved {
			return nil, errNotApproved
		}
		var after models.PlanPricing
		if err = decodeStrict(req.After, &after); err != nil {
			return nil, err
		}
		if err = ValidatePlanPricing(plan.PricingOf(), after); err != nil {
			return nil, err
		}
		return s.file(businessID, models.PricingEntityPlan, plan.ID, plan.Name, plan.PricingOf(), after, plan.PricingOf() == after, actorID)
	case models.PricingEntityAddOn:
		addOn, err := s.addOnRepo.FindByIDAndBusinessID(req.EntityID, businessID)
		if err != nil {
			return nil, err
		}
		if addOn == nil {
			return nil, utils.ErrNotFound
		}
		if addOn.ApprovalStatus != models.ApprovalApproved {
			return nil, errNotApproved
		}
		var after models.AddOnPricing
		if err = decodeStrict(req.After, &after); err != nil {
			return nil, err
		}
		if err = ValidateAddOnPricing(addOn.PricingOf(), after); err != nil {
			return nil, err
		}
		return s.file(businessID, models.PricingEntityAddOn, addOn.ID, addOn.Name, addOn.PricingOf(), after, addOn.PricingOf() == after, actorID)
	case models.PricingEntityCoupon:
		c, err := s.couponRepo.FindByIDAndBusinessID(req.EntityID, businessID)
		if err != nil {
			return nil, err
		}
		if c == nil {
			return nil, utils.ErrNotFound
		}
		if c.ApprovalStatus != models.ApprovalApproved {
			return nil, errNotApproved
		}
		var after models.CouponPricing
		if err = decodeStrict(req.After, &after); err != nil {
			return nil, err
		}
		after = after.WithDurationOf(c.PricingOf())
		if err = validateCouponPricing(c, after); err != nil {
			return nil, err
		}
		return s.file(businessID, models.PricingEntityCoupon, c.ID, c.Code, c.PricingOf(), after, c.PricingOf().Equal(after), actorID)
	}
	return nil, userError(utils.ErrBadRequest, "entity_type harus coupon, plan, atau add_on.")
}

// UpdatePlan applies a sales user's plan update: name and other non-price
// fields change right away, a new price, billing cycle or trial length
// becomes a pending request. The request is filed first, so a refused
// request changes nothing.
func (s *ApprovalService) UpdatePlan(id, businessID string, req models.UpdatePlanRequest, actorID string) (*models.Plan, *models.PricingApproval, error) {
	plan, err := s.planRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, nil, err
	}
	if plan == nil {
		return nil, nil, utils.ErrNotFound
	}
	if plan.ApprovalStatus != models.ApprovalApproved {
		// A new plan still waiting is approved as it stands: edit it directly
		// (its request follows). A rejected one is refused by the service.
		if _, err = s.plans.Update(id, businessID, req, actorID); err != nil {
			return nil, nil, err
		}
		plan, err = s.plans.GetByID(id, businessID)
		return plan, nil, err
	}
	if err = checkName(req.Name); err != nil {
		return nil, nil, err
	}
	after, err := NextPlanPricing(plan.PricingOf(), req)
	if err != nil {
		return nil, nil, err
	}
	var approval *models.PricingApproval
	if after != plan.PricingOf() {
		if approval, err = s.file(businessID, models.PricingEntityPlan, plan.ID, plan.Name, plan.PricingOf(), after, false, actorID); err != nil {
			return nil, nil, err
		}
	}
	if req.Name != "" || req.Meta != nil {
		rest := models.UpdatePlanRequest{Name: req.Name, Meta: req.Meta}
		if _, err = s.plans.Update(id, businessID, rest, actorID); err != nil {
			return nil, approval, err
		}
	}
	plan, err = s.plans.GetByID(id, businessID)
	return plan, approval, err
}

// UpdateAddOn is UpdatePlan for add-ons: price and billing cycle wait for an admin.
func (s *ApprovalService) UpdateAddOn(id, businessID string, req models.UpdateAddOnRequest, actorID string) (*models.AddOn, *models.PricingApproval, error) {
	addOn, err := s.addOnRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, nil, err
	}
	if addOn == nil {
		return nil, nil, utils.ErrNotFound
	}
	if addOn.ApprovalStatus != models.ApprovalApproved {
		if _, err = s.addOns.Update(id, businessID, req, actorID); err != nil {
			return nil, nil, err
		}
		addOn, err = s.addOns.GetByID(id, businessID)
		return addOn, nil, err
	}
	if err = checkName(req.Name); err != nil {
		return nil, nil, err
	}
	after, err := NextAddOnPricing(addOn.PricingOf(), req)
	if err != nil {
		return nil, nil, err
	}
	var approval *models.PricingApproval
	if after != addOn.PricingOf() {
		if approval, err = s.file(businessID, models.PricingEntityAddOn, addOn.ID, addOn.Name, addOn.PricingOf(), after, false, actorID); err != nil {
			return nil, nil, err
		}
	}
	if req.Name != "" || req.Meta != nil || req.VisibleInCheckout != nil {
		rest := models.UpdateAddOnRequest{Name: req.Name, Meta: req.Meta, VisibleInCheckout: req.VisibleInCheckout}
		if _, err = s.addOns.Update(id, businessID, rest, actorID); err != nil {
			return nil, approval, err
		}
	}
	addOn, err = s.addOns.GetByID(id, businessID)
	return addOn, approval, err
}

// CreatePlan creates a plan for a sales user: it cannot be sold until an
// admin approves it.
func (s *ApprovalService) CreatePlan(businessID string, req models.CreatePlanRequest, actorID string) (*models.Plan, *models.PricingApproval, error) {
	plan, approval, err := s.plans.CreatePending(businessID, req, actorID)
	if err != nil {
		return nil, nil, err
	}
	plan, err = s.plans.GetByID(plan.ID, businessID)
	return plan, approval, err
}

// CreateAddOn creates an add-on for a sales user: it cannot be sold until an
// admin approves it.
func (s *ApprovalService) CreateAddOn(businessID string, req models.CreateAddOnRequest, actorID string) (*models.AddOn, *models.PricingApproval, error) {
	addOn, approval, err := s.addOns.CreatePending(businessID, req, actorID)
	if err != nil {
		return nil, nil, err
	}
	addOn, err = s.addOns.GetByID(addOn.ID, businessID)
	return addOn, approval, err
}

// CreateCoupon creates a coupon for a sales user: it cannot be used until
// an admin approves it.
func (s *ApprovalService) CreateCoupon(businessID string, req models.CreateCouponRequest, actorID string) (*models.Coupon, *models.PricingApproval, error) {
	return s.coupons.CreatePending(businessID, req, actorID)
}

// UpdateCoupon applies a sales user's coupon update. A coupon still waiting
// for approval changes directly (its request follows). On an approved
// coupon the code changes directly and a new discount, usage limit or expiry
// becomes a pending request.
func (s *ApprovalService) UpdateCoupon(id, businessID string, req models.UpdateCouponRequest, actorID string) (*models.Coupon, *models.PricingApproval, error) {
	c, err := s.couponRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, nil, err
	}
	if c == nil {
		return nil, nil, utils.ErrNotFound
	}
	if c.ApprovalStatus != models.ApprovalApproved {
		c, err = s.coupons.Update(id, businessID, req, actorID)
		if err != nil {
			return nil, nil, err
		}
		c, err = s.coupons.GetByID(id, businessID)
		return c, nil, err
	}
	after, err := couponsvc.NextPricing(c.PricingOf(), req)
	if err != nil {
		return nil, nil, err
	}
	code := strings.TrimSpace(req.Code)
	if code != "" && code != c.Code {
		existing, err := s.couponRepo.FindByCode(businessID, code)
		if err != nil {
			return nil, nil, err
		}
		if existing != nil {
			return nil, nil, userError(utils.ErrConflict, "Kode kupon sudah dipakai.")
		}
	}
	var approval *models.PricingApproval
	if !after.Equal(c.PricingOf()) {
		if err = validateCouponPricing(c, after); err != nil {
			return nil, nil, err
		}
		if approval, err = s.file(businessID, models.PricingEntityCoupon, c.ID, c.Code, c.PricingOf(), after, false, actorID); err != nil {
			return nil, nil, err
		}
	}
	if code != "" && code != c.Code {
		if _, err = s.coupons.Update(id, businessID, models.UpdateCouponRequest{Code: code}, actorID); err != nil {
			return nil, approval, err
		}
	}
	c, err = s.coupons.GetByID(id, businessID)
	return c, approval, err
}

// file stores a pending update request with its activity entry.
func (s *ApprovalService) file(businessID, entityType, entityID, label string, before, after interface{}, same bool, actorID string) (*models.PricingApproval, error) {
	if same {
		return nil, errNoDiff
	}
	beforeRaw, err := json.Marshal(before)
	if err != nil {
		return nil, err
	}
	afterRaw, err := json.Marshal(after)
	if err != nil {
		return nil, err
	}
	a := &models.PricingApproval{
		BusinessID: businessID,
		EntityType: entityType,
		EntityID:   &entityID,
		Change:     models.PricingChange{Kind: models.PricingChangeUpdate, Label: label, Before: beforeRaw, After: afterRaw},
	}
	if actorID != "" {
		a.RequestedBy = &actorID
	}
	entry := audit.Entry(businessID, actorID, "request_pricing_change", entityType, entityID,
		toMap(beforeRaw), models.JSONMap{"kind": models.PricingChangeUpdate, "label": label, "after": toMap(afterRaw)})
	if err = s.approvals.Request(a, entry); err != nil {
		return nil, translate(err)
	}
	return a, nil
}

// NextPlanPricing returns a plan's money values after an update request:
// empty fields keep the current value, as in PlanService.Update.
func NextPlanPricing(cur models.PlanPricing, req models.UpdatePlanRequest) (models.PlanPricing, error) {
	next := cur
	if req.Price != 0 {
		next.Price = req.Price
	}
	if req.BillingCycle != "" {
		next.BillingCycle = req.BillingCycle
	}
	if req.TrialDays != nil {
		next.TrialDays = *req.TrialDays
	}
	return next, ValidatePlanPricing(cur, next)
}

// NextAddOnPricing returns an add-on's money values after an update request.
func NextAddOnPricing(cur models.AddOnPricing, req models.UpdateAddOnRequest) (models.AddOnPricing, error) {
	next := cur
	if req.Price != 0 {
		next.Price = req.Price
	}
	if req.BillingCycle != "" {
		next.BillingCycle = req.BillingCycle
	}
	return next, ValidateAddOnPricing(cur, next)
}

// errPrice is utils.ErrPrice with its message for the dashboard user.
var errPrice = userError(utils.ErrBadRequest, "Harga harus rupiah bulat (tanpa sen), lebih dari 0 dan paling besar Rp9.999.999.999.")

// ValidatePlanPricing checks requested plan money values. A price kept as it
// is (cur) is accepted even if it predates the whole-rupiah rule.
func ValidatePlanPricing(cur, next models.PlanPricing) error {
	if next.Price != cur.Price && !utils.WholeRupiah(next.Price) {
		return errPrice
	}
	if !validCycle(next.BillingCycle) || next.TrialDays < 0 {
		return userError(utils.ErrBadRequest, "Siklus tagihan atau masa uji coba tidak valid.")
	}
	return nil
}

// ValidateAddOnPricing checks requested add-on money values, like ValidatePlanPricing.
func ValidateAddOnPricing(cur, next models.AddOnPricing) error {
	if next.Price != cur.Price && !utils.WholeRupiah(next.Price) {
		return errPrice
	}
	if !validCycle(next.BillingCycle) {
		return userError(utils.ErrBadRequest, "Siklus tagihan tidak valid.")
	}
	return nil
}

func validateCouponPricing(c *models.Coupon, p models.CouponPricing) error {
	if err := couponsvc.ValidateChange(c.Code, c.PricingOf(), p); err != nil {
		if errors.Is(err, utils.ErrDiscount) {
			return userError(utils.ErrBadRequest, "Diskon nominal harus rupiah bulat; diskon persen lebih dari 0 sampai 100, paling banyak dua angka desimal.")
		}
		if errors.Is(err, couponsvc.ErrDuration) {
			return userError(utils.ErrBadRequest, "Durasi kupon harus sekali, berulang 1 sampai 120 tagihan, atau selamanya.")
		}
		return err
	}
	if p.MaxUsage != nil && *p.MaxUsage < c.UsedCount {
		return userError(utils.ErrBadRequest, "Batas pemakaian lebih kecil dari pemakaian saat ini.")
	}
	return nil
}

func validCycle(cycle string) bool {
	return cycle == "monthly" || cycle == "yearly"
}

func checkName(name string) error {
	if name == "" {
		return nil
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return userError(utils.ErrBadRequest, "Nama tidak valid.")
	}
	return nil
}

func decodeStrict(raw json.RawMessage, v interface{}) error {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return userError(utils.ErrBadRequest, "Nilai after tidak valid.")
	}
	return nil
}

func toMap(raw []byte) models.JSONMap {
	var m models.JSONMap
	_ = json.Unmarshal(raw, &m)
	return m
}
