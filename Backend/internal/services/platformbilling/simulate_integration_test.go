package platformbilling

import (
	"context"
	"errors"
	"os"
	"testing"

	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

func TestSimulatePaymentPostgres(t *testing.T) {
	if os.Getenv("PLATFORM_BILLING_INTEGRATION") != "1" {
		t.Skip("set PLATFORM_BILLING_INTEGRATION=1 to run isolated PostgreSQL integration test")
	}
	db := platformTestDB(t)
	const business = "5f0c1d7e-2a43-4b8e-9c61-0d2f3a4b5c6d"
	const other = "6a1d2e8f-3b54-4c9f-8d72-1e3a4b5c6d7e"
	const admin = "00000000-0000-4000-8000-0000000000a1"
	if _, err := db.Exec(`INSERT INTO businesses(id,name) VALUES ('` + business + `','Sim'),('` + other + `','Other');
INSERT INTO users(id,business_id,name,email,password,role) VALUES ('` + admin + `','` + business + `','Owner','sim@example.com','unused','admin')`); err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(db, &fakeProvider{sessions: map[string]*provider.XenditSessionResponse{}}, "https://app.invalid", "https://app.invalid")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	checkout, err := svc.Start(ctx, business, admin, true)
	if err != nil {
		t.Fatal(err)
	}

	// Off by default: the endpoint must not exist unless enabled at startup.
	if err := svc.SimulatePayment(ctx, business); !errors.Is(err, utils.ErrNotFound) {
		t.Fatalf("simulation ran while disabled: %v", err)
	}
	svc.EnableSimulation()
	if err := svc.SimulatePayment(ctx, other); !errors.Is(err, utils.ErrNotFound) {
		t.Fatalf("simulation paid another business's checkout: %v", err)
	}
	if err := svc.SimulatePayment(ctx, business); err != nil {
		t.Fatal(err)
	}
	var state struct {
		Invoice string `db:"invoice"`
		Session string `db:"session"`
		Sub     string `db:"sub"`
	}
	if err := db.Get(&state, `SELECT i.status AS invoice, cs.status AS session, s.status AS sub
 FROM platform_invoices i JOIN platform_checkout_sessions cs ON cs.invoice_id=i.id
 JOIN platform_subscriptions s ON s.business_id=i.business_id WHERE i.id=$1`, checkout.InvoiceID); err != nil {
		t.Fatal(err)
	}
	if state.Invoice != "paid" || state.Session != "completed" || state.Sub != "active" {
		t.Fatalf("simulated payment left %+v", state)
	}
	// Nothing left to pay: a second call finds no active checkout.
	if err := svc.SimulatePayment(ctx, business); !errors.Is(err, utils.ErrNotFound) {
		t.Fatalf("second simulation: %v", err)
	}
}
