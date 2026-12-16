package routes

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	audithttp "pay-langgan/internal/handlers/audit"
	"pay-langgan/internal/handlers/billing"
	brandinghttp "pay-langgan/internal/handlers/branding"
	"pay-langgan/internal/handlers/catalog"
	"pay-langgan/internal/handlers/coupon"
	"pay-langgan/internal/handlers/customer"
	"pay-langgan/internal/handlers/emailevents"
	"pay-langgan/internal/handlers/identity"
	notificationshttp "pay-langgan/internal/handlers/notifications"
	paymenthttp "pay-langgan/internal/handlers/payment"
	adminhttp "pay-langgan/internal/handlers/platformadmin"
	platformhttp "pay-langgan/internal/handlers/platformbilling"
	portalhttp "pay-langgan/internal/handlers/portal"
	pricinghttp "pay-langgan/internal/handlers/pricing"
	"pay-langgan/internal/handlers/revenue"
	"pay-langgan/internal/handlers/subscription"
	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"

	"github.com/labstack/echo/v4"
)

type SkipperFunc func(c echo.Context) bool

type AllHandlers struct {
	Auth            *identity.AuthHandler
	Business        *identity.BusinessHandler
	User            *identity.UserHandler
	Service         *catalog.ServiceHandler
	Product         *catalog.ProductHandler
	Plan            *catalog.PlanHandler
	AddOn           *catalog.AddOnHandler
	Coupon          *coupon.CouponHandler
	Pricing         *pricinghttp.Handler
	Customer        *customer.CustomerHandler
	Subscription    *subscription.SubscriptionHandler
	Invoice         *billing.InvoiceHandler
	InvoiceEmail    *billing.EmailHandler
	EmailEvents     *emailevents.Handler
	Branding        *brandinghttp.Handler
	Portal          *portalhttp.Handler
	Checkout        *paymenthttp.CheckoutHandler
	Merchant        *paymenthttp.MerchantIntegrationHandler
	BusinessGateway *paymenthttp.BusinessGatewayHandler
	PlatformBilling *platformhttp.Handler
	Dashboard       *revenue.DashboardHandler
	Audit           *audithttp.Handler
	Notifications   *notificationshttp.Handler
	PlatformAdmin   *adminhttp.Handler
	// PlatformStatus reads a business's PayLanggan subscription status; with
	// it, an inactive business gets a read-only dashboard.
	PlatformStatus middlewares.PlatformStatusFunc
	// PublicPlatformPlans lists the plans shown on the landing page.
	PublicPlatformPlans echo.HandlerFunc
}

func RegisterRoutes(e *echo.Echo, h *AllHandlers, jwtSecret string) {
	api := e.Group("/api/v1")

	api.POST("/signup", h.Auth.Signup)
	if h.PublicPlatformPlans != nil {
		api.GET("/public/platform-plans", h.PublicPlatformPlans)
	}
	api.POST("/login", h.Auth.Login)
	api.POST("/forgot-password", h.Auth.ForgotPassword, h.Auth.PasswordResetLimit())
	api.POST("/reset-password", h.Auth.ResetPassword, h.Auth.PasswordResetLimit())
	if h.Portal != nil {
		portal := api.Group("/portal/:site", h.Portal.Headers, h.Portal.RateLimit())
		portal.GET("", h.Portal.Business)
		portal.POST("/request-link", h.Portal.Request)
		portal.POST("/exchange", h.Portal.Exchange)
		portal.GET("/overview", h.Portal.Overview)
		portal.POST("/logout", h.Portal.Logout)
		portal.GET("/invoices/:id", h.Portal.InvoiceDetail)
		portal.POST("/invoices/:id/checkout", h.Portal.Pay)
	}
	if h.InvoiceEmail != nil {
		api.GET("/invoice-emails/:token", h.InvoiceEmail.Public)
		api.GET("/invoice-emails/:token/download", h.InvoiceEmail.Download)
		api.POST("/invoice-emails/:token/checkout", h.InvoiceEmail.Pay)
		api.GET("/email-unsubscribe/:token", h.InvoiceEmail.UnsubscribePage)
		api.POST("/email-unsubscribe/:token", h.InvoiceEmail.Unsubscribe)
	}
	api.GET("/checkout/:token", h.Checkout.Get, h.Checkout.RateLimit(false))
	api.POST("/checkout/:token/cancel", h.Checkout.Cancel, h.Checkout.RateLimit(true))
	api.POST("/checkout/:token/session", h.Checkout.Start, h.Checkout.RateLimit(true))
	api.POST("/checkout/:token/card-payment", h.Checkout.ChargeMidtransCard, h.Checkout.RateLimit(true))
	api.POST("/checkout/:token/card-payment/verify", h.Checkout.VerifyMidtransCard, h.Checkout.RateLimit(true))
	api.POST("/checkout/:token/card-authorization", h.Checkout.AuthorizeMidtransTrialCard, h.Checkout.RateLimit(true))
	api.POST("/checkout/:token/card-authorization/verify", h.Checkout.VerifyMidtransTrialCard, h.Checkout.RateLimit(true))
	api.POST("/checkout/:token/card-registration", h.Checkout.RegisterMidtransTrialCard, h.Checkout.RateLimit(true))
	api.POST("/integrations/orders", h.Merchant.CreateOrder)
	api.GET("/integrations/orders/:reference", h.Merchant.GetOrder)
	api.POST("/embed/sites/:site/orders", h.Merchant.CreateEmbedOrder)
	api.GET("/embed/sites/:site/plans/:plan", h.Merchant.PreviewEmbedPlan)
	api.POST("/embed/sites/:site/ping", h.Merchant.PingEmbedSite)
	api.POST("/webhooks/xendit/payment-sessions", func(c echo.Context) error {
		c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 1<<20)
		body, err := io.ReadAll(c.Request().Body)
		if err != nil {
			return c.NoContent(http.StatusBadRequest)
		}
		var event struct {
			Data struct {
				ReferenceID string `json:"reference_id"`
			} `json:"data"`
		}
		if json.Unmarshal(body, &event) != nil {
			return c.NoContent(http.StatusBadRequest)
		}
		c.Request().Body = io.NopCloser(bytes.NewReader(body))
		if strings.HasPrefix(event.Data.ReferenceID, "platform_") {
			return h.PlatformBilling.Webhook(c)
		}
		return h.Checkout.XenditWebhook(c)
	})
	api.POST("/webhooks/business-gateways/:webhookID", h.Checkout.BusinessGatewayWebhook)
	api.POST("/webhooks/xendit/platform-payment-sessions", h.PlatformBilling.Webhook)
	if h.EmailEvents != nil {
		api.POST("/webhooks/email/ses", h.EmailEvents.SES)
		api.POST("/webhooks/email/brevo", h.EmailEvents.Brevo)
	}

	protected := api.Group("")
	protected.Use(middlewares.JWTAuth(jwtSecret, func(c echo.Context) bool {
		path := c.Path()
		method := c.Request().Method
		if method == http.MethodPost && (path == "/api/v1/signup" || path == "/api/v1/login") {
			return true
		}
		return false
	}))
	protected.Use(h.Auth.RequireCurrentSession)
	if h.PlatformStatus != nil {
		protected.Use(middlewares.RequirePlatformWritable(h.PlatformStatus))
	}

	registerIdentityRoutes(protected, h)
	registerCatalogRoutes(protected, h)
	registerCouponRoutes(protected, h)
	registerPricingRoutes(protected, h)
	registerCustomerRoutes(protected, h)
	registerSubscriptionRoutes(protected, h)
	registerBillingRoutes(protected, h)
	merchantKeys := protected.Group("/integrations/keys", middlewares.RequireTenantUser, middlewares.RequireRoles(models.RoleAdmin))
	merchantKeys.POST("", h.Merchant.CreateKey)
	merchantKeys.GET("", h.Merchant.ListKeys)
	merchantKeys.DELETE("/:id", h.Merchant.RevokeKey)
	businessGateway := protected.Group("/settings/payment-gateway", middlewares.RequireTenantUser, middlewares.RequireRoles(models.RoleAdmin))
	businessGateway.GET("", h.BusinessGateway.Get)
	businessGateway.PUT("", h.BusinessGateway.Save)
	businessGateway.DELETE("", h.BusinessGateway.Delete)
	webhookLogs := protected.Group("/settings/webhook-logs", middlewares.RequireTenantUser, middlewares.RequireRoles(models.RoleAdmin))
	webhookLogs.GET("", h.Checkout.ListWebhookLogs)
	webhookLogs.GET("/new-count", h.Checkout.NewWebhookCount)
	webhookLogs.POST("/seen", h.Checkout.MarkWebhookLogsSeen)
	embedSites := protected.Group("/integrations/embed-sites", middlewares.RequireTenantUser, middlewares.RequireRoles(models.RoleAdmin))
	embedSites.POST("", h.Merchant.CreateEmbedSite)
	embedSites.GET("", h.Merchant.ListEmbedSites)
	embedSites.DELETE("/:id", h.Merchant.RevokeEmbedSite)
	embedSites.PATCH("/:id", h.Merchant.UpdateEmbedSite)
	protected.GET("/platform-access", h.PlatformBilling.Access, middlewares.RequireTenantUser)
	platform := protected.Group("/platform", middlewares.RequireTenantUser, middlewares.RequireRoles(models.RoleAdmin))
	platform.GET("/plan", h.PlatformBilling.Plan)
	platform.GET("/subscription", h.PlatformBilling.Status)
	platform.GET("/invoices", h.PlatformBilling.Invoices)
	platform.GET("/invoices/:id/document", h.PlatformBilling.InvoiceDocument)
	platform.POST("/subscription/checkout", h.PlatformBilling.Start)
	platform.GET("/subscription/checkout", h.PlatformBilling.Resume)
	platform.POST("/subscription/checkout/simulate", h.PlatformBilling.SimulatePayment)
	platform.POST("/subscription/cancel", h.PlatformBilling.Cancel)
	platform.POST("/subscription/resume-renewal", h.PlatformBilling.ResumeRenewal)
	platform.POST("/subscription/reconsent", h.PlatformBilling.Reconsent)
	if h.Audit != nil {
		protected.GET("/audit-logs", h.Audit.List, middlewares.RequireTenantUser, middlewares.RequireRoles(models.RoleAdmin, models.RoleFinance))
	}
	if h.Notifications != nil {
		protected.GET("/notifications/counts", h.Notifications.Counts, middlewares.RequireTenantUser)
		protected.POST("/audit-logs/seen", h.Notifications.MarkActivitySeen, middlewares.RequireTenantUser, middlewares.RequireRoles(models.RoleAdmin, models.RoleFinance))
	}
	protected.GET("/dashboard/summary", h.Dashboard.Summary,
		middlewares.RequireTenantUser,
		middlewares.RequireRoles(models.RoleAdmin, models.RoleSales, models.RoleFinance),
	)
	protected.GET("/platform/dashboard/summary", h.Dashboard.PlatformSummary,
		middlewares.RequireRoles(models.RoleSuperAdmin),
	)
	if h.PlatformAdmin != nil {
		registerPlatformAdminRoutes(protected, h.PlatformAdmin)
	}
}

// registerPlatformAdminRoutes is the Super Admin console. These requests run
// on the platform database pool (see cmd/api/scope_router.go).
func registerPlatformAdminRoutes(protected *echo.Group, a *adminhttp.Handler) {
	g := protected.Group("/admin", middlewares.RequireRoles(models.RoleSuperAdmin))
	g.GET("/overview", a.Overview)
	g.GET("/overview/trends", a.Trends)
	g.GET("/businesses", a.ListBusinesses)
	g.GET("/businesses/:id", a.GetBusiness)
	g.GET("/businesses/:id/users", a.BusinessUsers)
	g.GET("/businesses/:id/customers", a.BusinessCustomers)
	g.GET("/businesses/:id/subscriptions", a.BusinessSubscriptions)
	g.GET("/businesses/:id/invoices", a.BusinessInvoices)
	g.GET("/businesses/:id/payments", a.BusinessPayments)
	g.GET("/businesses/:id/platform-invoices", a.BusinessPlatformInvoices)
	g.GET("/businesses/:id/activity", a.BusinessActivity)
	g.POST("/businesses/:id/suspend", a.Suspend)
	g.POST("/businesses/:id/reactivate", a.Reactivate)
	g.POST("/businesses/:id/platform-subscription/extend", a.Extend)
	g.GET("/platform-plans", a.Plans)
	g.PUT("/platform-plans/:id", a.UpdatePlan)
	g.GET("/platform-invoices", a.PlatformInvoices)
	g.POST("/platform-invoices/:id/mark-paid", a.MarkInvoicePaid)
	g.GET("/platform-invoices/:id/document", a.PlatformInvoiceDocument)
	g.GET("/platform-settings/invoice", a.InvoiceSettings)
	g.PUT("/platform-settings/invoice", a.UpdateInvoiceSettings)
	g.POST("/platform-settings/invoice/logo", a.UploadPlatformLogo)
	g.DELETE("/platform-settings/invoice/logo", a.RemovePlatformLogo)
	g.GET("/platform-settings/payment-gateway", a.PaymentGateway)
	g.PUT("/platform-settings/payment-gateway", a.SavePaymentGateway)
	g.POST("/platform-settings/payment-gateway/remove", a.RemovePaymentGateway)
	g.GET("/platform-charges", a.Charges)
	g.POST("/platform-charges/:id/resolve", a.ResolveCharge)
	g.GET("/health", a.Health)
	g.GET("/activity", a.Activity)
	g.GET("/team", a.Team)
	g.POST("/team", a.CreateMember)
	g.POST("/team/:id/deactivate", a.DeactivateMember)
}
