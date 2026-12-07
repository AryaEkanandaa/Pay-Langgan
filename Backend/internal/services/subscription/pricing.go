package subscription

import (
	"fmt"
	"math"
	"strings"
	"time"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/catalog"
	"pay-langgan/internal/repositories/coupon"
	billingsvc "pay-langgan/internal/services/billing"
	"pay-langgan/internal/utils"
)

type SubscriptionPricingService struct {
	db         *database.DB
	planRepo   *catalog.PlanRepository
	addOnRepo  *catalog.AddOnRepository
	couponRepo *coupon.CouponRepository
}

func NewSubscriptionPricingService(db *database.DB, planRepo *catalog.PlanRepository, addOnRepo *catalog.AddOnRepository, couponRepo *coupon.CouponRepository) *SubscriptionPricingService {
	return &SubscriptionPricingService{
		db:         db,
		planRepo:   planRepo,
		addOnRepo:  addOnRepo,
		couponRepo: couponRepo,
	}
}

func (s *SubscriptionPricingService) CalculatePreview(businessID string, req models.SubscriptionPreviewRequest) (*models.SubscriptionPreviewResponse, error) {
	req.CouponCode = strings.TrimSpace(req.CouponCode)
	plan, err := s.planRepo.FindByIDAndBusinessID(req.PlanID, businessID)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, utils.ErrNotFound
	}

	offer, err := loadPlanOffer(s.db, s.addOnRepo, plan, businessID)
	if err != nil {
		return nil, err
	}
	chosen, err := offer.resolve(req.AddOns, plan.BillingCycle)
	if err != nil {
		return nil, err
	}

	// The preview prices with billing.PriceQuote, the same rules (hundredths,
	// whole-rupiah percentage discounts) as the invoice this subscription gets.
	items := []models.SubscriptionPreviewItem{{Type: "plan", Name: plan.Name, Quantity: 1}}
	charges := []billingsvc.QuoteCharge{{Kind: "plan", Name: plan.Name, Quantity: 1, Cents: toCents(plan.Price), Cycle: plan.BillingCycle}}
	for _, a := range chosen {
		addOn := offer.addOns[a.AddOnID]
		items = append(items, models.SubscriptionPreviewItem{Type: "add_on", Name: addOn.Name, Quantity: a.Quantity})
		charges = append(charges, billingsvc.QuoteCharge{Kind: "add_on", Name: addOn.Name, Quantity: int64(a.Quantity), Cents: toCents(addOn.Price), Cycle: addOn.BillingCycle})
	}

	if req.CouponCode != "" {
		coup, err := s.couponRepo.FindByCode(businessID, req.CouponCode)
		if err != nil {
			return nil, err
		}
		if coup == nil {
			return nil, fmt.Errorf("%w: kupon %s tidak ditemukan", utils.ErrBadRequest, req.CouponCode)
		}
		if err := coup.Usable(time.Now()); err != nil {
			return nil, err
		}
		name := "Kupon " + req.CouponCode
		items = append(items, models.SubscriptionPreviewItem{Type: "discount", Name: name, Quantity: 1,
			DiscountDuration: coup.Duration, DiscountCycles: coup.DurationCycles})
		charges = append(charges, billingsvc.QuoteCharge{Kind: coup.DiscountType, Name: name, Quantity: 1, Cents: toCents(coup.DiscountValue)})
	}

	subtotals, total, err := billingsvc.PriceQuote(charges, plan.BillingCycle)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", utils.ErrBadRequest, err)
	}
	response := &models.SubscriptionPreviewResponse{TotalAmount: rupiah(total)}
	for i := range items {
		items[i].Subtotal = rupiah(subtotals[i])
		items[i].UnitPrice = rupiah(charges[i].Cents)
		switch items[i].Type {
		case "plan":
			response.PlanAmount += items[i].Subtotal
		case "add_on":
			response.AddOnAmount += items[i].Subtotal
		case "discount":
			items[i].UnitPrice = items[i].Subtotal
			response.DiscountAmount -= items[i].Subtotal
		}
	}
	response.Items = items
	return response, nil
}

// toCents converts a NUMERIC(12,2) amount to hundredths, as the invoice
// snapshot does ((price*100)::bigint).
func toCents(amount float64) int64 {
	return int64(math.Round(amount * 100))
}

func rupiah(cents int64) float64 {
	return float64(cents) / 100
}
