package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	// Embed the time zone database so dashboard time zones (for example
	// Asia/Makassar) work on servers and containers without system tzdata.
	_ "time/tzdata"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	audithttp "pay-langgan/internal/handlers/audit"
	billinghttp "pay-langgan/internal/handlers/billing"
	brandinghttp "pay-langgan/internal/handlers/branding"
	cataloghttp "pay-langgan/internal/handlers/catalog"
	couponhttp "pay-langgan/internal/handlers/coupon"
	customerhttp "pay-langgan/internal/handlers/customer"
	emaileventshttp "pay-langgan/internal/handlers/emailevents"
	identityhttp "pay-langgan/internal/handlers/identity"
	notificationshttp "pay-langgan/internal/handlers/notifications"
	paymenthttp "pay-langgan/internal/handlers/payment"
	adminhttp "pay-langgan/internal/handlers/platformadmin"
	platformhttp "pay-langgan/internal/handlers/platformbilling"
	portalhttp "pay-langgan/internal/handlers/portal"
	pricinghttp "pay-langgan/internal/handlers/pricing"
	revenuehttp "pay-langgan/internal/handlers/revenue"
	subscriptionhttp "pay-langgan/internal/handlers/subscription"
	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/repositories/audit"
	billingrepo "pay-langgan/internal/repositories/billing"
	catalogrepo "pay-langgan/internal/repositories/catalog"
	couponrepo "pay-langgan/internal/repositories/coupon"
	customerrepo "pay-langgan/internal/repositories/customer"
	identityrepo "pay-langgan/internal/repositories/identity"
	paymentrepo "pay-langgan/internal/repositories/payment"
	pricingrepo "pay-langgan/internal/repositories/pricing"
	revenuerepo "pay-langgan/internal/repositories/revenue"
	subscriptionrepo "pay-langgan/internal/repositories/subscription"
	"pay-langgan/internal/routes"
	auditsvc "pay-langgan/internal/services/audit"
	billingsvc "pay-langgan/internal/services/billing"
	brandingsvc "pay-langgan/internal/services/branding"
	catalogsvc "pay-langgan/internal/services/catalog"
	couponsvc "pay-langgan/internal/services/coupon"
	customersvc "pay-langgan/internal/services/customer"
	identitysvc "pay-langgan/internal/services/identity"
	notificationsvc "pay-langgan/internal/services/notifications"
	paymentsvc "pay-langgan/internal/services/payment"
	"pay-langgan/internal/services/platformaccess"
	adminsvc "pay-langgan/internal/services/platformadmin"
	platformsvc "pay-langgan/internal/services/platformbilling"
	"pay-langgan/internal/services/platformgateway"
	portalsvc "pay-langgan/internal/services/portal"
	pricingsvc "pay-langgan/internal/services/pricing"
	revenuesvc "pay-langgan/internal/services/revenue"
	subscriptionsvc "pay-langgan/internal/services/subscription"
	"pay-langgan/internal/services/suppression"
	"pay-langgan/internal/storage"
	"pay-langgan/internal/utils"
)

// sharedDeps are built once and used by every app.
type sharedDeps struct {
	confirmTOTP platformgateway.TOTPConfirmer
}

// buildApp builds the API for one database pool. billingDB is the worker
// pool: PayLanggan's own subscription tables (platform_*) are written only by
// the platform and the worker, never by a tenant role, so a business's
// subscription checkout runs there. Every platform billing query is scoped
// by the business ID from the verified session.
func buildApp(cfg *config.Config, db, billingDB *database.DB, shared *sharedDeps) (*echo.Echo, error) {
	authRepo := identityrepo.NewAuthRepository(db)
	authService := identitysvc.NewAuthService(authRepo, cfg)
	authHandler := identityhttp.NewAuthHandler(authService)

	businessRepo := identityrepo.NewBusinessRepository(db)
	userRepo := identityrepo.NewUserRepository(db)
	serviceRepo := catalogrepo.NewServiceRepository(db)
	productRepo := catalogrepo.NewProductRepository(db)
	planRepo := catalogrepo.NewPlanRepository(db)
	addOnRepo := catalogrepo.NewAddOnRepository(db)
	couponRepo := couponrepo.NewCouponRepository(db)
	customerRepo := customerrepo.NewCustomerRepository(db)
	subRepo := subscriptionrepo.NewSubscriptionRepository(db)
	subAddOnRepo := subscriptionrepo.NewSubscriptionAddOnRepository(db)
	subCpnRepo := subscriptionrepo.NewSubscriptionCouponRepository(db)
	auditLogRepo := audit.NewAuditLogRepository(db)
	invoiceRepo := billingrepo.NewInvoiceRepository(db)
	checkoutRepo := paymentrepo.NewCheckoutRepository(db)
	businessService := identitysvc.NewBusinessService(businessRepo)
	userService := identitysvc.NewUserService(userRepo)
	serviceService := catalogsvc.NewServiceService(serviceRepo)
	productService := catalogsvc.NewProductService(productRepo, serviceRepo)
	planService := catalogsvc.NewPlanService(planRepo, productRepo)
	addOnService := catalogsvc.NewAddOnService(addOnRepo, productRepo, serviceRepo)
	couponService := couponsvc.NewCouponService(couponRepo)
	pricingService := pricingsvc.NewApprovalService(pricingrepo.NewApprovalRepository(db), planRepo, addOnRepo, couponRepo, planService, addOnService, couponService)
	customerService := customersvc.NewCustomerService(customerRepo)
	subscriptionPricingService := subscriptionsvc.NewSubscriptionPricingService(db, planRepo, addOnRepo, couponRepo)
	subscriptionService := subscriptionsvc.NewSubscriptionService(db, subRepo, subAddOnRepo, subCpnRepo, auditLogRepo, planRepo, productRepo, serviceRepo, addOnRepo, couponRepo, customerRepo, invoiceRepo)
	dashboardRepo := revenuerepo.NewDashboardRepository(db)
	dashboardService := revenuesvc.NewDashboardService(dashboardRepo)
	invoiceService := billingsvc.NewInvoiceService(db, invoiceRepo)
	// PayLanggan's own Xendit key: saved in the Super Admin console, or .env.
	envXendit, err := platformgateway.EnvClient(cfg.XenditSecretKey, cfg.XenditCallbackToken, cfg.XenditBaseURL, cfg.XenditMock)
	if err != nil {
		return nil, fmt.Errorf("configure Xendit: %w", err)
	}
	xenditProvider := platformgateway.NewResolver(billingDB, cfg.SecretVaultOrNil(), envXendit, cfg.XenditBaseURL, cfg.XenditMock)
	businessGatewayService := paymentsvc.NewBusinessGatewayService(db, cfg.SecretVaultOrNil(), cfg.APIPublicURL)
	checkoutService, err := paymentsvc.NewCheckoutService(db, checkoutRepo, xenditProvider, cfg.AppPublicURL, cfg.XenditReturnBaseURL, cfg.CheckoutTTL)
	if err != nil {
		return nil, fmt.Errorf("configure checkout: %w", err)
	}
	checkoutService.SetBusinessGatewayResolver(businessGatewayService)
	checkoutService.SetMidtransTrialAuthAmount(cfg.MidtransTrialAuthAmountOrDefault())
	checkoutService.SetPublicLinkSecret(cfg.JWTSecret)
	merchantService := paymentsvc.NewMerchantIntegrationService(db, checkoutService, invoiceRepo)
	platformService, err := platformsvc.NewService(billingDB, xenditProvider, cfg.AppPublicURL, cfg.XenditReturnBaseURL)
	if err != nil {
		return nil, fmt.Errorf("configure platform billing: %w", err)
	}
	if cfg.XenditMock && cfg.AppEnv != "production" {
		// The mock card form cannot load, so local checkouts are finished
		// with POST /platform/subscription/checkout/simulate instead.
		platformService.EnableSimulation()
		log.Printf("XENDIT_MOCK is on: platform checkouts can be paid with the simulate endpoint")
	}

	businessHandler := identityhttp.NewBusinessHandler(businessService)
	userHandler := identityhttp.NewUserHandler(userService)
	serviceHandler := cataloghttp.NewServiceHandler(serviceService)
	productHandler := cataloghttp.NewProductHandler(productService)
	planHandler := cataloghttp.NewPlanHandler(planService)
	addOnHandler := cataloghttp.NewAddOnHandler(addOnService)
	couponHandler := couponhttp.NewCouponHandler(couponService)
	planHandler.Approvals = pricingService
	addOnHandler.Approvals = pricingService
	couponHandler.Approvals = pricingService
	customerHandler := customerhttp.NewCustomerHandler(customerService)
	subscriptionHandler := subscriptionhttp.NewSubscriptionHandler(subscriptionService, subscriptionPricingService)
	dashboardHandler := revenuehttp.NewDashboardHandler(dashboardService)
	invoiceHandler := billinghttp.NewInvoiceHandler(invoiceService)
	checkoutHandler := paymenthttp.NewCheckoutHandler(checkoutService)
	merchantHandler := paymenthttp.NewMerchantIntegrationHandler(merchantService)
	businessGatewayHandler := paymenthttp.NewBusinessGatewayHandler(businessGatewayService)

	e := echo.New()
	// c.RealIP() (request logs) follows the same rule as the rate limits.
	e.IPExtractor = utils.ClientIP

	e.Use(middleware.RequestID())
	// Request log without the secrets carried in token paths.
	e.Use(middlewares.RequestLogger())
	e.Use(middlewares.SecurityHeaders(cfg.IsProduction()))
	e.Use(middleware.Recover())
	e.Use(middleware.CORS())
	// Handlers that accept large bodies set their own smaller limits; this is a
	// safety net for every other route.
	e.Use(middleware.BodyLimit("4M"))
	// Compress JSON responses. Logos are already compressed images.
	e.Use(middleware.GzipWithConfig(middleware.GzipConfig{
		MinLength: 1024,
		Skipper: func(c echo.Context) bool {
			return strings.HasPrefix(c.Request().URL.Path, "/public-assets/")
		},
	}))
	e.GET("/public-assets/invoice-logos/:file", billinghttp.InvoiceLogoAsset(cfg))
	// Asset storage for business logos. Without PUBLIC_ASSET_URL uploads are
	// refused with a clear message instead of stopping the API.
	assetStore, err := storage.New(storage.FromConfig(cfg))
	if err != nil {
		log.Printf("asset storage unavailable: %v", err)
		assetStore = nil
	}
	if local, ok := assetStore.(*storage.LocalStore); ok {
		e.GET("/public-assets/*", brandinghttp.LocalAsset(local))
	}

	e.GET("/health", func(c echo.Context) error {
		return c.JSON(200, map[string]interface{}{
			"success": true,
			"message": fmt.Sprintf("%s is running", cfg.AppName),
			"data": map[string]interface{}{
				"app_name": cfg.AppName,
				"env":      cfg.AppEnv,
			},
		})
	})

	// Readiness check for a load balancer or container platform: it fails
	// when this process cannot reach PostgreSQL.
	e.GET("/health/ready", func(c echo.Context) error {
		ctx, cancel := context.WithTimeout(c.Request().Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]interface{}{"success": false, "message": "database unavailable"})
		}
		return c.JSON(http.StatusOK, map[string]interface{}{"success": true, "message": "ready"})
	})

	platformBillingHandler := &platformhttp.Handler{Service: platformService}
	routes.RegisterRoutes(e, &routes.AllHandlers{
		Auth:                authHandler,
		Business:            businessHandler,
		User:                userHandler,
		Service:             serviceHandler,
		Product:             productHandler,
		Plan:                planHandler,
		AddOn:               addOnHandler,
		Coupon:              couponHandler,
		Pricing:             &pricinghttp.Handler{Service: pricingService},
		Customer:            customerHandler,
		Subscription:        subscriptionHandler,
		Invoice:             invoiceHandler,
		InvoiceEmail:        &billinghttp.EmailHandler{Invoice: invoiceService, Checkout: checkoutService, Config: cfg},
		EmailEvents:         &emaileventshttp.Handler{Service: suppression.NewService(db, cfg.SESTopicARN, cfg.BrevoWebhookToken)},
		Branding:            &brandinghttp.Handler{Service: brandingsvc.NewService(db, assetStore)},
		Portal:              &portalhttp.Handler{Service: portalsvc.NewService(db, cfg), Invoice: invoiceService, Checkout: checkoutService},
		Checkout:            checkoutHandler,
		Merchant:            merchantHandler,
		BusinessGateway:     businessGatewayHandler,
		PlatformBilling:     platformBillingHandler,
		PublicPlatformPlans: platformBillingHandler.PublicPlans,
		PlatformStatus: func(ctx context.Context, businessID string) (string, error) {
			return platformaccess.Status(ctx, db, businessID)
		},
		Dashboard:     dashboardHandler,
		Audit:         &audithttp.Handler{Service: auditsvc.NewService(auditLogRepo)},
		Notifications: &notificationshttp.Handler{Service: notificationsvc.NewService(db)},
		PlatformAdmin: &adminhttp.Handler{
			Service: adminsvc.NewService(db, xenditProvider), Customers: customerService, Subscription: subscriptionService,
			Invoices: invoiceService, Audit: auditsvc.NewService(auditLogRepo), Dashboard: dashboardService,
			Branding: brandingsvc.NewService(db, assetStore),
			Gateway: platformgateway.NewService(db, cfg.SecretVaultOrNil(), shared.confirmTOTP, cfg.APIPublicURL,
				envXendit != nil && !cfg.XenditMock, cfg.XenditMock, xenditProvider.Invalidate),
		},
	}, cfg.JWTSecret)

	return e, nil
}

// checkConfig runs the API and worker configuration checks (they read the
// same environment) and reports the result without starting anything:
// deploy/server/deploy.sh calls it before migrating. Exit code 1 means the
// API or the worker would refuse to start.
func checkConfig(cfg *config.Config) int {
	failed := false
	for _, check := range []struct {
		name     string
		validate func() ([]string, error)
	}{{"API", cfg.Validate}, {"worker", cfg.ValidateWorker}} {
		warnings, err := check.validate()
		for _, warning := range warnings {
			fmt.Printf("%s: peringatan: %s\n", check.name, warning)
		}
		if err != nil {
			fmt.Printf("%s: GAGAL: %s\n", check.name, err)
			failed = true
		}
	}
	if failed {
		return 1
	}
	fmt.Printf("Konfigurasi valid (APP_ENV=%s).\n", cfg.AppEnv)
	return 0
}

func main() {
	onlyCheck := flag.Bool("check-config", false, "periksa konfigurasi API dan worker lalu keluar")
	flag.Parse()
	cfg := config.Load()
	if *onlyCheck {
		os.Exit(checkConfig(cfg))
	}
	warnings, err := cfg.Validate()
	for _, warning := range warnings {
		log.Printf("config warning: %s", warning)
	}
	if err != nil {
		log.Fatal(err)
	}
	// Outside production an invalid list is only a warning above; then no
	// proxy is trusted, so forwarded addresses are ignored rather than guessed.
	if proxies, proxyErr := utils.ParseTrustedProxies(cfg.TrustedProxies); proxyErr == nil {
		utils.SetTrustedProxies(proxies)
	}
	identityDB, err := database.NewIdentity(cfg.DBHost, cfg.DBPort, cfg.RLSIdentityDBUser, cfg.RLSIdentityDBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		log.Fatalf("Identity database unavailable: %v", err)
	}
	defer identityDB.Close()
	resolverDB, err := database.NewResolver(cfg.DBHost, cfg.DBPort, cfg.RLSResolverDBUser, cfg.RLSResolverDBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		log.Fatalf("Resolver database unavailable: %v", err)
	}
	defer resolverDB.Close()
	workerDB, err := database.NewWorker(cfg.DBHost, cfg.DBPort, cfg.RLSWorkerDBUser, cfg.RLSWorkerDBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		log.Fatalf("Webhook database unavailable: %v", err)
	}
	defer workerDB.Close()
	platformDB, err := database.NewPlatform(cfg.DBHost, cfg.DBPort, cfg.RLSPlatformDBUser, cfg.RLSPlatformDBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		log.Fatalf("Platform database unavailable: %v", err)
	}
	defer platformDB.Close()
	// Sensitive console changes ask the Super Admin for a fresh TOTP code,
	// checked on the identity pool that holds the TOTP secrets.
	shared := &sharedDeps{confirmTOTP: identitysvc.NewAuthService(identityrepo.NewAuthRepository(identityDB), cfg).ConfirmSuperAdminTOTP}
	identityApp, err := buildApp(cfg, identityDB, workerDB, shared)
	if err != nil {
		log.Fatal(err)
	}
	workerApp, err := buildApp(cfg, workerDB, workerDB, shared)
	if err != nil {
		log.Fatal(err)
	}
	platformApp, err := buildApp(cfg, platformDB, workerDB, shared)
	if err != nil {
		log.Fatal(err)
	}
	router := newScopeRouter(cfg, resolverDB, workerDB, shared, identityApp, workerApp, platformApp)
	defer router.close()
	addr := fmt.Sprintf(":%s", cfg.AppPort)
	server := &http.Server{
		Addr:    addr,
		Handler: router,
		// Timeouts stop slow or stuck clients from holding connections open.
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErr := make(chan error, 1)
	go func() {
		log.Printf("%s starting on %s with PostgreSQL RLS", cfg.AppName, addr)
		serverErr <- server.ListenAndServe()
	}()
	select {
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server stopped: %v", err)
		}
	case <-ctx.Done():
		// Finish requests in progress before closing database pools, so a
		// deploy or restart does not cut off payments halfway.
		log.Printf("shutting down, waiting for requests in progress")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown incomplete: %v", err)
		}
	}
}
