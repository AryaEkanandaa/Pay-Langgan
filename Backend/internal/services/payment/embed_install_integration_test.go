package payment_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v4"
	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	paymenthttp "pay-langgan/internal/handlers/payment"
	billingrepo "pay-langgan/internal/repositories/billing"
	paymentrepo "pay-langgan/internal/repositories/payment"
	paymentservice "pay-langgan/internal/services/payment"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

// Run with PAYMENT_INTEGRATION=1. paylanggan.js pings once per page view;
// only pings from the registered website count, at most one write a minute.
func TestEmbedInstallCheckPostgres(t *testing.T) {
	const biz = "b4e3c702-c7fa-595f-a950-3a764254372b"
	db := paymentTestDB(t)
	xendit, err := provider.NewXenditProvider("", "callback-secret", "https://api.xendit.co", true)
	if err != nil {
		t.Fatal(err)
	}
	checkout, err := paymentservice.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), xendit,
		"http://localhost:5173", "https://paylanggan.example", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	checkout.SetPublicLinkSecret("test-only-public-link-secret")
	svc := paymentservice.NewMerchantIntegrationService(db, checkout, billingrepo.NewInvoiceRepository(db))
	ctx := context.Background()
	site, err := svc.CreateEmbedSite(ctx, biz, paymentservice.CreateEmbedSiteRequest{})
	if err != nil || site.InstallStatus != "not_seen" || site.LastSeenAt != nil {
		t.Fatalf("new site: %+v %v", site, err)
	}

	// Without a registered website nothing can be verified.
	if _, err = svc.RecordEmbedPing(ctx, site.PublicID, "https://toko.example", 3); !errors.Is(err, paymentservice.ErrEmbedOriginMismatch) {
		t.Fatalf("ping without registered website: %v", err)
	}
	if _, err = svc.UpdateEmbedSiteOrigin(ctx, biz, site.ID, "https://toko.example/harga"); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatalf("origin with a path: %v", err)
	}
	if _, err = svc.UpdateEmbedSiteOrigin(ctx, "262acc66-6817-5440-bee6-6a5fbe4a2aba", site.ID, "https://toko.example"); !errors.Is(err, utils.ErrNotFound) {
		t.Fatalf("another business changed the website: %v", err)
	}
	updated, err := svc.UpdateEmbedSiteOrigin(ctx, biz, site.ID, "HTTPS://Toko.Example/")
	if err != nil || updated.Origin != "https://toko.example" || updated.InstallStatus != "not_seen" {
		t.Fatalf("register website: %+v %v", updated, err)
	}

	for _, origin := range []string{"", "https://evil.example", "http://toko.example", "https://toko.example.evil.example", "null"} {
		if _, err = svc.RecordEmbedPing(ctx, site.PublicID, origin, 3); !errors.Is(err, paymentservice.ErrEmbedOriginMismatch) {
			t.Fatalf("ping from %q: %v", origin, err)
		}
	}
	if _, err = svc.RecordEmbedPing(ctx, "pl_site_unknown", "https://toko.example", 3); !errors.Is(err, utils.ErrNotFound) {
		t.Fatalf("unknown site: %v", err)
	}
	if sites, _ := svc.ListEmbedSites(ctx, biz); sites[0].InstallStatus != "not_seen" || sites[0].LastSeenAt != nil {
		t.Fatalf("wrong origins marked the site installed: %+v", sites[0])
	}

	written, err := svc.RecordEmbedPing(ctx, site.PublicID, "https://toko.example", 3)
	if err != nil || !written {
		t.Fatalf("first ping: %v %v", written, err)
	}
	if written, err = svc.RecordEmbedPing(ctx, site.PublicID, "https://toko.example", 9); err != nil || written {
		t.Fatalf("second ping within a minute wrote again: %v %v", written, err)
	}
	sites, err := svc.ListEmbedSites(ctx, biz)
	if err != nil || len(sites) != 1 || sites[0].InstallStatus != "installed" || sites[0].LastSeenAt == nil ||
		sites[0].CheckoutButtons == nil || *sites[0].CheckoutButtons != 3 {
		t.Fatalf("installed site: %+v %v", sites, err)
	}
	if _, err = db.Exec(`UPDATE merchant_embed_sites SET last_seen_at=NOW()-INTERVAL '2 minutes' WHERE id=$1`, site.ID); err != nil {
		t.Fatal(err)
	}
	if written, err = svc.RecordEmbedPing(ctx, site.PublicID, "https://toko.example", 5000); err != nil || !written {
		t.Fatalf("ping after a minute: %v %v", written, err)
	}
	if sites, _ = svc.ListEmbedSites(ctx, biz); *sites[0].CheckoutButtons != paymentservice.MaxEmbedButtons {
		t.Fatalf("button count not capped: %d", *sites[0].CheckoutButtons)
	}

	// The public response carries no data, whatever the outcome.
	handler := paymenthttp.NewMerchantIntegrationHandler(svc)
	e := echo.New()
	ping := func(siteID, origin, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/embed/sites/"+siteID+"/ping", strings.NewReader(body))
		req.Header.Set("Content-Type", "text/plain;charset=UTF-8")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("site")
		c.SetParamValues(siteID)
		if err := handler.PingEmbedSite(c); err != nil {
			t.Fatal(err)
		}
		return rec
	}
	for _, tc := range []struct {
		site, origin, body string
		status             int
	}{
		{site.PublicID, "https://toko.example", `{"buttons":2}`, http.StatusNoContent},
		{site.PublicID, "https://evil.example", `{"buttons":2}`, http.StatusForbidden},
		{site.PublicID, "", `{"buttons":2}`, http.StatusForbidden},
		{site.PublicID, "https://toko.example", `not json`, http.StatusBadRequest},
		{site.PublicID, "https://toko.example", strings.Repeat("x", 2048), http.StatusRequestEntityTooLarge},
		{"pl_site_unknown", "https://toko.example", `{}`, http.StatusNotFound},
	} {
		rec := ping(tc.site, tc.origin, tc.body)
		if rec.Code != tc.status || rec.Body.Len() != 0 {
			t.Fatalf("ping %s from %q: %d %q", tc.site, tc.origin, rec.Code, rec.Body.String())
		}
	}
	// Ten pings a minute per visitor IP; the six above count too. A refusal
	// has no body either.
	for i := 0; i < 4; i++ {
		if rec := ping(site.PublicID, "https://toko.example", `{}`); rec.Code != http.StatusNoContent {
			t.Fatalf("ping %d within the limit: %d", 7+i, rec.Code)
		}
	}
	if rec := ping(site.PublicID, "https://toko.example", `{}`); rec.Code != http.StatusTooManyRequests || rec.Body.Len() != 0 || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("eleventh ping: %d %q", rec.Code, rec.Body.String())
	}

	// A new website starts the check over.
	if updated, err = svc.UpdateEmbedSiteOrigin(ctx, biz, site.ID, "https://shop.example"); err != nil || updated.InstallStatus != "not_seen" || updated.LastSeenAt != nil {
		t.Fatalf("changed website kept the old sighting: %+v %v", updated, err)
	}
	if _, err = svc.RecordEmbedPing(ctx, site.PublicID, "https://toko.example", 3); !errors.Is(err, paymentservice.ErrEmbedOriginMismatch) {
		t.Fatalf("old website still accepted: %v", err)
	}

	// Through the tenant role and RLS, the ping works for this business only.
	var schema string
	if err = db.Get(&schema, `SELECT current_schema()`); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load()
	tenantFor := func(businessID string) *database.DB {
		dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s search_path=%s options='-c role=paylanggan_tenant -c app.business_id=%s'",
			cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode, schema, businessID)
		pool, err := sqlx.Connect("postgres", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = pool.Close() })
		return &database.DB{DB: pool}
	}
	tenantSvc := func(pool *database.DB) *paymentservice.MerchantIntegrationService {
		return paymentservice.NewMerchantIntegrationService(pool, checkout, billingrepo.NewInvoiceRepository(pool))
	}
	own := tenantSvc(tenantFor(biz))
	if written, err = own.RecordEmbedPing(ctx, site.PublicID, "https://shop.example", 1); err != nil || !written {
		t.Fatalf("tenant pool ping: %v %v", written, err)
	}
	if _, err = db.Exec(`INSERT INTO businesses(id,name,meta) VALUES ('262acc66-6817-5440-bee6-6a5fbe4a2aba','Other','{}')`); err != nil {
		t.Fatal(err)
	}
	other := tenantSvc(tenantFor("262acc66-6817-5440-bee6-6a5fbe4a2aba"))
	if _, err = other.RecordEmbedPing(ctx, site.PublicID, "https://shop.example", 1); !errors.Is(err, utils.ErrNotFound) {
		t.Fatalf("another business's pool saw the site: %v", err)
	}
}
