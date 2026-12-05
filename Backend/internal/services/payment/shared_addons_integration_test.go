package payment_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"pay-langgan/internal/models"
	auditrepo "pay-langgan/internal/repositories/audit"
	billingrepo "pay-langgan/internal/repositories/billing"
	catalogrepo "pay-langgan/internal/repositories/catalog"
	couponrepo "pay-langgan/internal/repositories/coupon"
	customerrepo "pay-langgan/internal/repositories/customer"
	paymentrepo "pay-langgan/internal/repositories/payment"
	subscriptionrepo "pay-langgan/internal/repositories/subscription"
	catalogsvc "pay-langgan/internal/services/catalog"
	payment "pay-langgan/internal/services/payment"
	subscriptionsvc "pay-langgan/internal/services/subscription"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

// Add-ons belong to a service, are attached to its products as mandatory,
// recommended or optional, and archived catalog items stop being sold.
func TestSharedAddOnsAndArchive(t *testing.T) {
	const biz = "b4e3c702-c7fa-595f-a950-3a764254372b"
	const service = "00000000-0000-4000-8000-000000000001"
	const pro = "00000000-0000-4000-8000-000000000001"
	const basic = "00000000-0000-4000-8000-000000000003"
	const admin = "00000000-0000-4000-8000-00000000a001"
	db := paymentTestDB(t)
	if _, err := db.Exec(`
 INSERT INTO platform_subscriptions(business_id,status,paid_through) VALUES('b4e3c702-c7fa-595f-a950-3a764254372b','active',NOW()+INTERVAL '1 month');
 INSERT INTO users(id,business_id,name,email,password,role) VALUES('00000000-0000-4000-8000-00000000a001','b4e3c702-c7fa-595f-a950-3a764254372b','Admin','admin@example.com','not-a-real-password','admin');
 INSERT INTO products(id,service_id,name) VALUES('00000000-0000-4000-8000-000000000003','00000000-0000-4000-8000-000000000001','Basic product');
 INSERT INTO plans(id,product_id,name,price,billing_cycle) VALUES('00000000-0000-4000-8000-000000000003','00000000-0000-4000-8000-000000000003','Basic',100000,'monthly');
 INSERT INTO services(id,business_id,name) VALUES('00000000-0000-4000-8000-000000000009','b4e3c702-c7fa-595f-a950-3a764254372b','Other service');
 INSERT INTO products(id,service_id,name) VALUES('00000000-0000-4000-8000-000000000009','00000000-0000-4000-8000-000000000009','Other product');`); err != nil {
		t.Fatal(err)
	}
	addOnRepo := catalogrepo.NewAddOnRepository(db)
	planRepo := catalogrepo.NewPlanRepository(db)
	productRepo := catalogrepo.NewProductRepository(db)
	serviceRepo := catalogrepo.NewServiceRepository(db)
	addOns := catalogsvc.NewAddOnService(addOnRepo, productRepo, serviceRepo)
	plans := catalogsvc.NewPlanService(planRepo, productRepo)
	subs := subscriptionsvc.NewSubscriptionService(db, subscriptionrepo.NewSubscriptionRepository(db), subscriptionrepo.NewSubscriptionAddOnRepository(db),
		subscriptionrepo.NewSubscriptionCouponRepository(db), auditrepo.NewAuditLogRepository(db), planRepo, productRepo,
		serviceRepo, addOnRepo, couponrepo.NewCouponRepository(db), customerrepo.NewCustomerRepository(db), billingrepo.NewInvoiceRepository(db))
	pricing := subscriptionsvc.NewSubscriptionPricingService(db, planRepo, addOnRepo, couponrepo.NewCouponRepository(db))

	support, err := addOns.Create(biz, models.CreateAddOnRequest{ServiceID: service, Name: "Support", Price: 20000, BillingCycle: "monthly"}, "")
	if err != nil || support.ServiceID != service || len(support.Attachments) != 0 {
		t.Fatalf("create shared add-on: %+v %v", support, err)
	}
	extra, err := addOns.Create(biz, models.CreateAddOnRequest{ProductID: basic, Attachment: models.AttachmentRecommended, Name: "Extra", Price: 5000, BillingCycle: "monthly"}, "")
	if err != nil || extra.ServiceID != service || len(extra.Attachments) != 1 || extra.Attachments[0].Attachment != models.AttachmentRecommended {
		t.Fatalf("create attached add-on: %+v %v", extra, err)
	}
	if _, err = addOns.Attach(pro, support.ID, biz, models.AttachmentMandatory, ""); err != nil {
		t.Fatal(err)
	}
	attached, err := addOns.Attach(basic, support.ID, biz, models.AttachmentOptional, "")
	if err != nil || len(attached.Attachments) != 2 {
		t.Fatalf("attach to second product: %+v %v", attached, err)
	}
	if _, err = addOns.Attach("00000000-0000-4000-8000-000000000009", support.ID, biz, models.AttachmentOptional, ""); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("attach across services: %v", err)
	}
	if _, err = addOns.Attach(pro, support.ID, biz, "always", ""); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("unknown attachment accepted: %v", err)
	}

	// Checkout lists the mandatory add-on first and charges it without being chosen.
	gateway, _ := provider.NewXenditProvider("", "test-secret", "https://api.xendit.co", true)
	checkout, err := payment.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), gateway, "http://localhost:5173", "https://paylanggan.example", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	checkout.SetPublicLinkSecret("test-only-public-link-secret")
	merchant := payment.NewMerchantIntegrationService(db, checkout, billingrepo.NewInvoiceRepository(db))
	ctx := context.Background()
	site, err := merchant.CreateEmbedSite(ctx, biz, payment.CreateEmbedSiteRequest{})
	if err != nil {
		t.Fatal(err)
	}
	quote, err := merchant.QuoteEmbedPlan(ctx, site.PublicID, pro, nil, "")
	if err != nil || quote.Amount != 170000 || len(quote.AddOns) != 1 || quote.AddOns[0].Attachment != models.AttachmentMandatory {
		t.Fatalf("mandatory add-on quote: %+v %v", quote, err)
	}
	if _, err = merchant.QuoteEmbedPlan(ctx, site.PublicID, pro, []payment.CheckoutAddOn{{AddOnID: extra.ID, Quantity: 1}}, ""); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("add-on of another product accepted: %v", err)
	}

	// New subscriptions get the mandatory add-on and refuse add-ons of other products.
	preview, err := pricing.CalculatePreview(biz, models.SubscriptionPreviewRequest{PlanID: pro})
	if err != nil || preview.AddOnAmount != 20000 {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	created, err := subs.Create(biz, admin, models.CreateSubscriptionRequest{CustomerID: "00000000-0000-4000-8000-000000000001", PlanID: pro})
	if err != nil || len(created.AddOns) != 1 || created.AddOns[0].AddOnID != support.ID {
		t.Fatalf("subscription without mandatory add-on: %+v %v", created, err)
	}
	if _, err = subs.Create(biz, admin, models.CreateSubscriptionRequest{CustomerID: "00000000-0000-4000-8000-000000000001", PlanID: pro,
		AddOns: []models.CreateSubAddOnItem{{AddOnID: extra.ID, Quantity: 1}}}); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("add-on of another product accepted: %v", err)
	}

	// Archived plans keep their subscriptions but cannot start new ones.
	if _, err = plans.SetArchived(basic, biz, true, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = subs.Create(biz, admin, models.CreateSubscriptionRequest{CustomerID: "00000000-0000-4000-8000-000000000001", PlanID: basic}); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("archived plan accepted: %v", err)
	}
	restored, err := plans.SetArchived(basic, biz, false, "")
	if err != nil || restored.ArchivedAt != nil {
		t.Fatalf("restore plan: %+v %v", restored, err)
	}
	used, err := plans.GetByID(pro, biz)
	if err != nil || used.SubscriptionCount < 1 {
		t.Fatalf("subscription count: %+v %v", used, err)
	}
	if err = plans.Delete(pro, biz, ""); !errors.Is(err, utils.ErrConflict) {
		t.Fatalf("deleting a used plan: %v", err)
	}

	// An archived add-on is no longer offered nor charged automatically.
	if _, err = addOns.SetArchived(support.ID, biz, true, ""); err != nil {
		t.Fatal(err)
	}
	quote, err = merchant.QuoteEmbedPlan(ctx, site.PublicID, pro, nil, "")
	if err != nil || quote.Amount != 150000 || len(quote.AddOns) != 0 {
		t.Fatalf("archived add-on still offered: %+v %v", quote, err)
	}
	detached, err := addOns.Detach(basic, support.ID, biz, "")
	if err != nil || len(detached.Attachments) != 1 {
		t.Fatalf("detach: %+v %v", detached, err)
	}
	if _, err = addOns.Detach(basic, support.ID, biz, ""); !errors.Is(err, utils.ErrNotFound) {
		t.Fatalf("detach twice: %v", err)
	}
}
