package pricing

import (
	"errors"
	"testing"
	"time"

	"pay-langgan/internal/models"
	"pay-langgan/internal/utils"
)

func TestNextPlanPricingKeepsEmptyFields(t *testing.T) {
	cur := models.PlanPricing{Price: 150000, BillingCycle: "monthly", TrialDays: 7}
	got, err := NextPlanPricing(cur, models.UpdatePlanRequest{Name: "Baru"})
	if err != nil || got != cur {
		t.Fatalf("name only changed pricing: %+v %v", got, err)
	}
	zero := 0
	got, err = NextPlanPricing(cur, models.UpdatePlanRequest{Price: 99000, BillingCycle: "yearly", TrialDays: &zero})
	if err != nil || got != (models.PlanPricing{Price: 99000, BillingCycle: "yearly", TrialDays: 0}) {
		t.Fatalf("pricing update: %+v %v", got, err)
	}
	negative := -1
	for _, req := range []models.UpdatePlanRequest{{BillingCycle: "weekly"}, {TrialDays: &negative}} {
		if _, err := NextPlanPricing(cur, req); !errors.Is(err, utils.ErrBadRequest) {
			t.Fatalf("%+v: want bad request, got %v", req, err)
		}
	}
}

func TestNextAddOnPricing(t *testing.T) {
	cur := models.AddOnPricing{Price: 25000, BillingCycle: "monthly"}
	if got, err := NextAddOnPricing(cur, models.UpdateAddOnRequest{Name: "x"}); err != nil || got != cur {
		t.Fatalf("name only changed pricing: %+v %v", got, err)
	}
	if got, err := NextAddOnPricing(cur, models.UpdateAddOnRequest{Price: 30000}); err != nil || got.Price != 30000 || got.BillingCycle != "monthly" {
		t.Fatalf("price update: %+v %v", got, err)
	}
	if _, err := NextAddOnPricing(cur, models.UpdateAddOnRequest{BillingCycle: "daily"}); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("invalid cycle accepted: %v", err)
	}
}

func TestCouponPricingEqual(t *testing.T) {
	ten, eleven := 10, 11
	at := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	sameInstant := at.In(time.FixedZone("WIB", 7*3600))
	base := models.CouponPricing{DiscountType: "percentage", DiscountValue: 10, MaxUsage: &ten, ExpiresAt: &at}
	if !base.Equal(models.CouponPricing{DiscountType: "percentage", DiscountValue: 10, MaxUsage: &ten, ExpiresAt: &sameInstant}) {
		t.Fatal("same instant in another zone must be equal")
	}
	for _, other := range []models.CouponPricing{
		{DiscountType: "fixed", DiscountValue: 10, MaxUsage: &ten, ExpiresAt: &at},
		{DiscountType: "percentage", DiscountValue: 11, MaxUsage: &ten, ExpiresAt: &at},
		{DiscountType: "percentage", DiscountValue: 10, MaxUsage: &eleven, ExpiresAt: &at},
		{DiscountType: "percentage", DiscountValue: 10, MaxUsage: nil, ExpiresAt: &at},
		{DiscountType: "percentage", DiscountValue: 10, MaxUsage: &ten, ExpiresAt: nil},
	} {
		if base.Equal(other) {
			t.Fatalf("%+v must differ from %+v", other, base)
		}
	}
}

func TestCouponUsable(t *testing.T) {
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	past, one := now.Add(-time.Hour), 1
	cases := []struct {
		name string
		c    models.Coupon
		ok   bool
	}{
		{"approved", models.Coupon{ApprovalStatus: models.ApprovalApproved}, true},
		{"pending", models.Coupon{ApprovalStatus: models.ApprovalPending}, false},
		{"rejected", models.Coupon{ApprovalStatus: models.ApprovalRejected}, false},
		{"missing status", models.Coupon{}, false},
		{"expired", models.Coupon{ApprovalStatus: models.ApprovalApproved, ExpiresAt: &past}, false},
		{"used up", models.Coupon{ApprovalStatus: models.ApprovalApproved, MaxUsage: &one, UsedCount: 1}, false},
	}
	for _, tc := range cases {
		err := tc.c.Usable(now)
		if tc.ok != (err == nil) || err != nil && !errors.Is(err, models.ErrCouponUnusable) {
			t.Errorf("%s: %v", tc.name, err)
		}
		if tc.c.IsValid() != tc.ok && tc.name != "expired" {
			t.Errorf("%s: IsValid=%v", tc.name, tc.c.IsValid())
		}
	}
}

func TestUserErrorKeepsKindAndMessage(t *testing.T) {
	if !errors.Is(errPending, utils.ErrConflict) || Message(errPending, "x") != errPending.Error() {
		t.Fatalf("pending error: %v", errPending)
	}
	if Message(utils.ErrConflict, "fallback") != "fallback" {
		t.Fatal("plain errors use the fallback message")
	}
}
