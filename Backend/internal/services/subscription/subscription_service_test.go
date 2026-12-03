package subscription

import (
	"errors"
	"testing"

	"pay-langgan/internal/models"
	"pay-langgan/internal/utils"
)

func TestSubscriptionServiceCreateValidation(t *testing.T) {
	service := NewSubscriptionService(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	tests := []struct {
		name string
		req  models.CreateSubscriptionRequest
	}{
		{name: "missing customer", req: models.CreateSubscriptionRequest{PlanID: "00000000-0000-4000-8000-000000000001"}},
		{name: "missing plan", req: models.CreateSubscriptionRequest{CustomerID: "00000000-0000-4000-8000-000000000001"}},
		{name: "invalid add-on id", req: models.CreateSubscriptionRequest{
			CustomerID: "00000000-0000-4000-8000-000000000001", PlanID: "00000000-0000-4000-8000-000000000001", AddOns: []models.CreateSubAddOnItem{{AddOnID: "", Quantity: 1}},
		}},
		{name: "invalid add-on quantity", req: models.CreateSubscriptionRequest{
			CustomerID: "00000000-0000-4000-8000-000000000001", PlanID: "00000000-0000-4000-8000-000000000001", AddOns: []models.CreateSubAddOnItem{{AddOnID: "00000000-0000-4000-8000-000000000001", Quantity: 0}},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.Create("biz-1", "00000000-0000-4000-8000-000000000001", tt.req)
			if !errors.Is(err, utils.ErrBadRequest) {
				t.Fatalf("Create() error = %v, want bad request", err)
			}
		})
	}
}

func TestSubscriptionServiceActionValidation(t *testing.T) {
	service := NewSubscriptionService(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	if _, err := service.AddAddOn("00000000-0000-4000-8000-000000000001", "biz-1", "00000000-0000-4000-8000-000000000001", "", 1); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("AddAddOn() error = %v, want bad request", err)
	}
	if _, err := service.AddAddOn("00000000-0000-4000-8000-000000000001", "biz-1", "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000001", 0); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("AddAddOn() error = %v, want bad request", err)
	}
	if _, err := service.ApplyCoupon("00000000-0000-4000-8000-000000000001", "biz-1", "00000000-0000-4000-8000-000000000001", "   "); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("ApplyCoupon() error = %v, want bad request", err)
	}
}
