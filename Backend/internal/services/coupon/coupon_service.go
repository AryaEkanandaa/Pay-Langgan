package coupon

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/repositories/coupon"
	"pay-langgan/internal/repositories/pricing"
	"pay-langgan/internal/utils"
)

type CouponService struct {
	couponRepo *coupon.CouponRepository
}

func NewCouponService(couponRepo *coupon.CouponRepository) *CouponService {
	return &CouponService{couponRepo: couponRepo}
}

func (s *CouponService) GetAll(businessID string, page, limit int, search string) ([]models.Coupon, int, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	return s.couponRepo.FindAll(businessID, page, limit, search)
}

func (s *CouponService) GetByID(id string, businessID string) (*models.Coupon, error) {
	c, err := s.couponRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, utils.ErrNotFound
	}
	return c, nil
}

func (s *CouponService) Create(businessID string, req models.CreateCouponRequest, actorID string) (*models.Coupon, error) {
	c, _, err := s.create(businessID, req, false, actorID)
	return c, err
}

// CreatePending creates a coupon that cannot be used until an admin approves
// it, and files its approval request in the same transaction. Used when
// sales creates a coupon.
func (s *CouponService) CreatePending(businessID string, req models.CreateCouponRequest, actorID string) (*models.Coupon, *models.PricingApproval, error) {
	return s.create(businessID, req, true, actorID)
}

func (s *CouponService) create(businessID string, req models.CreateCouponRequest, pending bool, actorID string) (*models.Coupon, *models.PricingApproval, error) {
	req.Code = strings.TrimSpace(req.Code)
	if err := Validate(req.Code, req.DiscountType, req.DiscountValue, req.MaxUsage, req.ExpiresAt); err != nil {
		return nil, nil, err
	}

	existing, err := s.couponRepo.FindByCode(businessID, req.Code)
	if err != nil {
		return nil, nil, err
	}
	if existing != nil {
		return nil, nil, utils.ErrConflict
	}

	c := &models.Coupon{
		BusinessID:    businessID,
		Code:          req.Code,
		DiscountType:  req.DiscountType,
		DiscountValue: req.DiscountValue,
		MaxUsage:      req.MaxUsage,
		ExpiresAt:     req.ExpiresAt,
	}

	entries := []models.AuditLog{audit.Entry(businessID, actorID, "create_coupon", "coupon", "", nil, models.JSONMap{"code": c.Code})}
	var approval *models.PricingApproval
	var then func(q audit.Execer, id string) error
	if pending {
		c.ApprovalStatus = models.ApprovalPending
		after, err := json.Marshal(c.PricingOf())
		if err != nil {
			return nil, nil, err
		}
		approval = &models.PricingApproval{
			BusinessID: businessID,
			EntityType: models.PricingEntityCoupon,
			Change:     models.PricingChange{Kind: models.PricingChangeCreate, Label: c.Code, After: after},
		}
		if actorID != "" {
			approval.RequestedBy = &actorID
		}
		then = func(q audit.Execer, id string) error {
			approval.EntityID = &id
			return pricing.Insert(q, approval)
		}
		entries = append(entries, audit.Entry(businessID, actorID, "request_pricing_change", "coupon", "", nil,
			models.JSONMap{"kind": models.PricingChangeCreate, "label": c.Code, "after": c.PricingOf()}))
	}
	err = s.couponRepo.CreateThen(c, then, entries...)
	if err != nil {
		if errors.Is(err, coupon.ErrDuplicate) {
			return nil, nil, utils.ErrConflict
		}
		return nil, nil, err
	}
	if approval != nil {
		approval.Status = models.ApprovalPending
	}
	return c, approval, nil
}

func (s *CouponService) Update(id string, businessID string, req models.UpdateCouponRequest, actorID string) (*models.Coupon, error) {
	c, err := s.couponRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, utils.ErrNotFound
	}
	if c.ApprovalStatus == models.ApprovalRejected {
		return nil, ErrRejected
	}
	before := c.Code

	if req.Code != "" {
		req.Code = strings.TrimSpace(req.Code)
		if req.Code != c.Code {
			existing, err := s.couponRepo.FindByCode(businessID, req.Code)
			if err != nil {
				return nil, err
			}
			if existing != nil {
				return nil, utils.ErrConflict
			}
		}
		c.Code = req.Code
	}
	next, err := NextPricing(c.PricingOf(), req)
	if err != nil {
		return nil, err
	}
	if err := ValidateChange(c.Code, c.PricingOf(), next); err != nil {
		return nil, err
	}
	c.DiscountType, c.DiscountValue, c.MaxUsage, c.ExpiresAt = next.DiscountType, next.DiscountValue, next.MaxUsage, next.ExpiresAt
	if len(c.Code) > 50 || (c.MaxUsage != nil && *c.MaxUsage < c.UsedCount) {
		return nil, fmt.Errorf("%w: invalid coupon limits", utils.ErrBadRequest)
	}

	err = s.couponRepo.Update(c, audit.Entry(businessID, actorID, "update_coupon", "coupon", c.ID, models.JSONMap{"code": before}, models.JSONMap{"code": c.Code}))
	if err != nil {
		if errors.Is(err, coupon.ErrDuplicate) {
			return nil, utils.ErrConflict
		}
		return nil, err
	}
	return c, nil
}

func (s *CouponService) Delete(id string, businessID string, actorID string) error {
	c, err := s.couponRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return err
	}
	if c == nil {
		return utils.ErrNotFound
	}

	return s.couponRepo.Delete(id, businessID, audit.Entry(businessID, actorID, "delete_coupon", "coupon", id, models.JSONMap{"code": c.Code}, nil))
}

// ErrRejected means the coupon was rejected by an admin; it can only be deleted.
var ErrRejected = errors.New("Kupon ini ditolak admin dan tidak bisa diubah. Hapus lalu buat kupon baru.")

// NextPricing returns the discount after an update request: empty or zero
// fields keep the current value.
func NextPricing(cur models.CouponPricing, req models.UpdateCouponRequest) (models.CouponPricing, error) {
	if req.DiscountType != "" {
		if req.DiscountType != "percentage" && req.DiscountType != "fixed" {
			return cur, utils.ErrBadRequest
		}
		cur.DiscountType = req.DiscountType
	}
	if req.DiscountValue > 0 {
		cur.DiscountValue = req.DiscountValue
	}
	if req.MaxUsage != nil {
		cur.MaxUsage = req.MaxUsage
	}
	if req.ExpiresAt != nil {
		cur.ExpiresAt = req.ExpiresAt
	}
	return cur, nil
}

// Validate checks the fields of a new coupon.
func Validate(code, discountType string, discountValue float64, maxUsage *int, expiresAt *time.Time) error {
	if err := validateCode(code); err != nil {
		return err
	}
	if discountType != "percentage" && discountType != "fixed" {
		return utils.ErrBadRequest
	}
	if !utils.ValidDiscount(discountType, discountValue) {
		return utils.ErrDiscount
	}
	return validateLimits(maxUsage, expiresAt)
}

// ValidateChange checks a coupon after an update. A discount kept as it was
// is accepted even if it predates the current rules (a fixed discount with
// cents), so such a coupon can still get a new code, quota or expiry.
func ValidateChange(code string, cur, next models.CouponPricing) error {
	if err := validateCode(code); err != nil {
		return err
	}
	if next.DiscountType != "percentage" && next.DiscountType != "fixed" {
		return utils.ErrBadRequest
	}
	if (next.DiscountType != cur.DiscountType || next.DiscountValue != cur.DiscountValue) && !utils.ValidDiscount(next.DiscountType, next.DiscountValue) {
		return utils.ErrDiscount
	}
	return validateLimits(next.MaxUsage, next.ExpiresAt)
}

func validateCode(code string) error {
	if code == "" {
		return utils.ErrBadRequest
	}
	if len(code) > 50 {
		return fmt.Errorf("%w: code must be at most 50 characters", utils.ErrBadRequest)
	}
	return nil
}

func validateLimits(maxUsage *int, expiresAt *time.Time) error {
	if maxUsage != nil && *maxUsage < 1 {
		return utils.ErrBadRequest
	}
	if expiresAt != nil && expiresAt.IsZero() {
		return utils.ErrBadRequest
	}
	return nil
}
