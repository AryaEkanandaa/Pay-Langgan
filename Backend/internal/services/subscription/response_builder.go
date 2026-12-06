package subscription

import (
	"database/sql"
	"errors"
	"time"

	"pay-langgan/internal/models"
	pricingrepo "pay-langgan/internal/repositories/pricing"
)

func (s *SubscriptionService) buildDetailResponse(sub *models.Subscription, businessID string) (*models.SubscriptionDetailResponse, error) {
	resp := &models.SubscriptionDetailResponse{
		ID:         sub.ID,
		CustomerID: sub.CustomerID,
		PlanID:     sub.PlanID,
		Status:     sub.Status,
		StartDate:  sub.StartDate.Format(time.RFC3339),
		Meta:       sub.Meta,
		CreatedAt:  sub.CreatedAt.Format(time.RFC3339),
	}

	if sub.NextBillingDate != nil {
		v := sub.NextBillingDate.Format(time.RFC3339Nano)
		resp.NextBillingDate = &v
	}
	if sub.EndDate != nil {
		v := sub.EndDate.Format(time.RFC3339)
		resp.EndDate = &v
	}
	if sub.TrialEndsAt != nil {
		v := sub.TrialEndsAt.Format(time.RFC3339)
		resp.TrialEndsAt = &v
	}

	cust, err := s.customerRepo.FindByID(sub.CustomerID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if cust != nil {
		resp.Customer = &models.SubscriptionCustomerInfo{
			ID:    cust.ID,
			Name:  cust.Name,
			Email: cust.Email,
		}
	}

	plan, err := s.planRepo.FindByID(sub.PlanID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if plan != nil {
		resp.Plan = &models.SubscriptionPlanInfo{
			ID:           plan.ID,
			Name:         plan.Name,
			Price:        plan.Price,
			BillingCycle: plan.BillingCycle,
			TrialDays:    plan.TrialDays,
		}

		product, err := s.productRepo.FindByID(plan.ProductID)
		if err != nil {
			return nil, err
		}
		if product != nil {
			resp.Product = &models.SubscriptionProductInfo{
				ID:   product.ID,
				Name: product.Name,
			}

			service, err := s.serviceRepo.FindByID(product.ServiceID)
			if err != nil {
				return nil, err
			}
			if service != nil {
				resp.Service = &models.SubscriptionServiceInfo{
					ID:   service.ID,
					Name: service.Name,
				}
			}
		}
	}

	// Add-ons and coupons are read with one query each, however many the
	// subscription has. A missing add-on or coupon leaves its fields empty.
	addOnItems, err := s.subAddOnRepo.FindBySubscriptionID(sub.ID)
	if err != nil {
		return nil, err
	}
	addOnIDs := make([]string, 0, len(addOnItems))
	for _, a := range addOnItems {
		addOnIDs = append(addOnIDs, a.AddOnID)
	}
	addOns, err := s.addOnRepo.FindByIDs(addOnIDs)
	if err != nil {
		return nil, err
	}
	for _, a := range addOnItems {
		addOnResp := models.SubscriptionAddOnResponse{
			ID:       a.ID,
			AddOnID:  a.AddOnID,
			Quantity: a.Quantity,
		}
		if addOn, ok := addOns[a.AddOnID]; ok {
			addOnResp.Name = addOn.Name
			addOnResp.Price = addOn.Price
		}
		resp.AddOns = append(resp.AddOns, addOnResp)
	}

	couponItems, err := s.subCpnRepo.FindBySubscriptionID(sub.ID)
	if err != nil {
		return nil, err
	}
	couponIDs := make([]string, 0, len(couponItems))
	for _, sc := range couponItems {
		couponIDs = append(couponIDs, sc.CouponID)
	}
	// A deleted coupon still discounts the subscriptions that use it.
	coupons, err := s.couponRepo.FindByIDsIncludingDeleted(couponIDs, businessID)
	if err != nil {
		return nil, err
	}
	for _, sc := range couponItems {
		coupResp := models.SubscriptionCouponResponse{
			ID:              sc.ID,
			CouponID:        sc.CouponID,
			Duration:        sc.Duration,
			DurationCycles:  sc.DurationCycles,
			RemainingCycles: sc.RemainingCycles,
		}
		if coup, ok := coupons[sc.CouponID]; ok {
			coupResp.Code = coup.Code
			coupResp.DiscountType = coup.DiscountType
			coupResp.DiscountValue = coup.DiscountValue
		}
		resp.Coupons = append(resp.Coupons, coupResp)
	}

	if models.SubscriptionCancellable(sub.Status) {
		if resp.PendingCancellation, err = pricingrepo.HasPendingCancel(s.db, businessID, sub.ID); err != nil {
			return nil, err
		}
	}

	return resp, nil
}
