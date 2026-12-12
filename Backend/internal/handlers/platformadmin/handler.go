// Package platformadmin serves the Super Admin console under /api/v1/admin.
// Business data is read through the same services the business dashboard
// uses, on the platform database pool, which can read but not change it.
package platformadmin

import (
	"errors"
	"strings"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	customerrepo "pay-langgan/internal/repositories/customer"
	auditsvc "pay-langgan/internal/services/audit"
	billingsvc "pay-langgan/internal/services/billing"
	brandingsvc "pay-langgan/internal/services/branding"
	customersvc "pay-langgan/internal/services/customer"
	adminsvc "pay-langgan/internal/services/platformadmin"
	"pay-langgan/internal/services/platformgateway"
	revenuesvc "pay-langgan/internal/services/revenue"
	subscriptionsvc "pay-langgan/internal/services/subscription"
	"pay-langgan/internal/utils"
	"time"

	"github.com/labstack/echo/v4"
)

type Handler struct {
	Service      *adminsvc.Service
	Customers    *customersvc.CustomerService
	Subscription *subscriptionsvc.SubscriptionService
	Invoices     *billingsvc.InvoiceService
	Audit        *auditsvc.Service
	Dashboard    *revenuesvc.DashboardService
	// Branding stores the PayLanggan logo; nil when asset storage is off.
	Branding *brandingsvc.Service
	// Gateway is PayLanggan's own Xendit key.
	Gateway *platformgateway.Service
}

// fail maps service errors to responses. Wrapped messages after the base
// error ("...: message") are written for the operator and shown as is.
func fail(c echo.Context, err error, fallback string) error {
	text := func(base error) string {
		msg := strings.TrimPrefix(err.Error(), base.Error()+": ")
		if msg == err.Error() {
			return fallback
		}
		return msg
	}
	switch {
	case errors.Is(err, utils.ErrNotFound):
		return utils.NotFound(c, "Data tidak ditemukan.")
	case errors.Is(err, utils.ErrBadRequest):
		return utils.BadRequest(c, text(utils.ErrBadRequest))
	case errors.Is(err, utils.ErrConflict):
		return utils.Conflict(c, text(utils.ErrConflict))
	default:
		c.Logger().Error(err)
		return utils.InternalError(c, fallback)
	}
}

func pageParams(c echo.Context) (int, int) {
	page, limit, _ := utils.ParsePagination(c)
	if c.QueryParam("limit") == "" {
		limit = 20
	}
	return adminsvc.Page(page, limit)
}

func list(c echo.Context, items interface{}, page, limit, total int) error {
	return utils.SuccessList(c, "OK", items, &models.Pagination{Page: page, Limit: limit, Total: total})
}

// business checks the :id parameter names an existing business.
func (h *Handler) business(c echo.Context) (string, error) {
	id := c.Param("id")
	if _, err := h.Service.Business(c.Request().Context(), id); err != nil {
		return "", err
	}
	return id, nil
}

func (h *Handler) Overview(c echo.Context) error {
	o, err := h.Service.Overview(c.Request().Context())
	if err != nil {
		return fail(c, err, "Ringkasan platform belum dapat dimuat.")
	}
	return utils.Success(c, "OK", o)
}

// Trends returns the ranged platform dashboard (revenue and new businesses)
// for the ?from/?to window at ?granularity, validated like the business one.
func (h *Handler) Trends(c echo.Context) error {
	granularity := c.QueryParam("granularity")
	if granularity == "" {
		granularity = "day"
	}
	if _, _, err := revenuesvc.ParseDashboardRange(c.QueryParam("from"), c.QueryParam("to"), granularity, time.UTC, time.Now()); err != nil {
		return utils.BadRequest(c, err.Error())
	}
	trends, err := h.Service.Trends(c.Request().Context(), c.QueryParam("from"), c.QueryParam("to"), granularity)
	if err != nil {
		return fail(c, err, "Tren platform belum dapat dimuat.")
	}
	return utils.Success(c, "OK", trends)
}

func (h *Handler) ListBusinesses(c echo.Context) error {
	page, limit := pageParams(c)
	rows, total, err := h.Service.ListBusinesses(c.Request().Context(), adminsvc.BusinessFilter{
		Search: c.QueryParam("search"), Status: c.QueryParam("status"), PlatformStatus: c.QueryParam("platform_status"),
		Page: page, Limit: limit,
	})
	if err != nil {
		return fail(c, err, "Daftar bisnis belum dapat dimuat.")
	}
	return list(c, rows, page, limit, total)
}

// GetBusiness returns the business and the same summary its admin sees.
func (h *Handler) GetBusiness(c echo.Context) error {
	ctx := c.Request().Context()
	detail, err := h.Service.Business(ctx, c.Param("id"))
	if err != nil {
		return fail(c, err, "Bisnis belum dapat dimuat.")
	}
	summary, err := h.Dashboard.GetSummary(detail.ID, models.RoleAdmin)
	if err != nil {
		return fail(c, err, "Ringkasan bisnis belum dapat dimuat.")
	}
	return utils.Success(c, "OK", map[string]interface{}{"business": detail, "summary": summary})
}

func (h *Handler) BusinessUsers(c echo.Context) error {
	id, err := h.business(c)
	if err != nil {
		return fail(c, err, "Tim belum dapat dimuat.")
	}
	rows, err := h.Service.Repo().BusinessUsers(c.Request().Context(), id)
	if err != nil {
		return fail(c, err, "Tim belum dapat dimuat.")
	}
	return utils.Success(c, "OK", rows)
}

func (h *Handler) BusinessCustomers(c echo.Context) error {
	id, err := h.business(c)
	if err != nil {
		return fail(c, err, "Pelanggan belum dapat dimuat.")
	}
	page, limit := pageParams(c)
	rows, total, err := h.Customers.GetAll(id, page, limit, customerrepo.ListFilter{Search: c.QueryParam("search"), Archived: customerrepo.ArchivedAll})
	if err != nil {
		return fail(c, err, "Pelanggan belum dapat dimuat.")
	}
	return list(c, rows, page, limit, total)
}

func (h *Handler) BusinessSubscriptions(c echo.Context) error {
	id, err := h.business(c)
	if err != nil {
		return fail(c, err, "Langganan belum dapat dimuat.")
	}
	page, limit := pageParams(c)
	rows, total, err := h.Subscription.List(id, page, limit, c.QueryParam("status"), c.QueryParam("search"))
	if err != nil {
		return fail(c, err, "Langganan belum dapat dimuat.")
	}
	return list(c, rows, page, limit, total)
}

func (h *Handler) BusinessInvoices(c echo.Context) error {
	id, err := h.business(c)
	if err != nil {
		return fail(c, err, "Invoice belum dapat dimuat.")
	}
	page, limit := pageParams(c)
	rows, total, err := h.Invoices.List(id, page, limit, c.QueryParam("status"), c.QueryParam("search"))
	if err != nil {
		return fail(c, err, "Invoice belum dapat dimuat.")
	}
	return list(c, rows, page, limit, total)
}

func (h *Handler) BusinessPayments(c echo.Context) error {
	id, err := h.business(c)
	if err != nil {
		return fail(c, err, "Pembayaran belum dapat dimuat.")
	}
	page, limit := pageParams(c)
	rows, total, err := h.Service.Repo().BusinessPayments(c.Request().Context(), id, page, limit)
	if err != nil {
		return fail(c, err, "Pembayaran belum dapat dimuat.")
	}
	return list(c, rows, page, limit, total)
}

func (h *Handler) BusinessPlatformInvoices(c echo.Context) error {
	id, err := h.business(c)
	if err != nil {
		return fail(c, err, "Tagihan platform belum dapat dimuat.")
	}
	page, limit := pageParams(c)
	rows, total, err := h.Service.Repo().PlatformInvoices(c.Request().Context(), id, c.QueryParam("status"), page, limit)
	if err != nil {
		return fail(c, err, "Tagihan platform belum dapat dimuat.")
	}
	return list(c, rows, page, limit, total)
}

func (h *Handler) BusinessActivity(c echo.Context) error {
	id, err := h.business(c)
	if err != nil {
		return fail(c, err, "Aktivitas belum dapat dimuat.")
	}
	page, limit := pageParams(c)
	entries, total, filter, err := h.Audit.List(id, auditsvc.Query{Page: page, Limit: limit})
	if err != nil {
		return fail(c, err, "Aktivitas belum dapat dimuat.")
	}
	return list(c, entries, filter.Page, filter.Limit, total)
}

func (h *Handler) Suspend(c echo.Context) error {
	var body struct {
		Reason string `json:"reason"`
	}
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data tidak valid.")
	}
	d, err := h.Service.Suspend(c.Request().Context(), c.Param("id"), body.Reason, middlewares.GetUserID(c))
	if err != nil {
		return fail(c, err, "Bisnis belum dapat ditangguhkan.")
	}
	return utils.Success(c, "Bisnis ditangguhkan.", d)
}

func (h *Handler) Reactivate(c echo.Context) error {
	d, err := h.Service.Reactivate(c.Request().Context(), c.Param("id"), middlewares.GetUserID(c))
	if err != nil {
		return fail(c, err, "Bisnis belum dapat diaktifkan kembali.")
	}
	return utils.Success(c, "Bisnis aktif kembali.", d)
}

func (h *Handler) Extend(c echo.Context) error {
	var body struct {
		Months int    `json:"months"`
		Note   string `json:"note"`
	}
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data tidak valid.")
	}
	d, err := h.Service.Extend(c.Request().Context(), c.Param("id"), body.Months, body.Note, middlewares.GetUserID(c))
	if err != nil {
		return fail(c, err, "Langganan belum dapat diperpanjang.")
	}
	return utils.Success(c, "Langganan diperpanjang.", d)
}

// Plans lists the PayLanggan plans with their businesses per status.
func (h *Handler) Plans(c echo.Context) error {
	plans, err := h.Service.Plans(c.Request().Context())
	if err != nil {
		return fail(c, err, "Paket PayLanggan belum dapat dimuat.")
	}
	return utils.Success(c, "Paket PayLanggan dimuat.", plans)
}

// UpdatePlan saves a plan; a new price is scheduled 30 days ahead.
func (h *Handler) UpdatePlan(c echo.Context) error {
	var body adminsvc.PlanInput
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data tidak valid.")
	}
	plan, err := h.Service.UpdatePlan(c.Request().Context(), c.Param("id"), body, middlewares.GetUserID(c))
	if err != nil {
		return fail(c, err, "Paket belum dapat disimpan.")
	}
	return utils.Success(c, "Paket disimpan.", plan)
}

func (h *Handler) PlatformInvoices(c echo.Context) error {
	page, limit := pageParams(c)
	rows, total, err := h.Service.Repo().PlatformInvoices(c.Request().Context(), "", c.QueryParam("status"), page, limit)
	if err != nil {
		return fail(c, err, "Tagihan platform belum dapat dimuat.")
	}
	return list(c, rows, page, limit, total)
}

func (h *Handler) MarkInvoicePaid(c echo.Context) error {
	var body struct {
		Note string `json:"note"`
	}
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data tidak valid.")
	}
	inv, err := h.Service.MarkInvoicePaid(c.Request().Context(), c.Param("id"), body.Note, middlewares.GetUserID(c))
	if err != nil {
		return fail(c, err, "Tagihan belum dapat ditandai lunas.")
	}
	return utils.Success(c, "Tagihan ditandai lunas.", inv)
}

func (h *Handler) Charges(c echo.Context) error {
	page, limit := pageParams(c)
	kind := c.QueryParam("kind")
	if kind != "checkout" {
		kind = "autopay"
	}
	rows, total, err := h.Service.Repo().Charges(c.Request().Context(), kind, c.QueryParam("status"), page, limit)
	if err != nil {
		return fail(c, err, "Daftar pembayaran platform belum dapat dimuat.")
	}
	return list(c, rows, page, limit, total)
}

func (h *Handler) ResolveCharge(c echo.Context) error {
	var body struct {
		Outcome string `json:"outcome"`
		Note    string `json:"note"`
	}
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data tidak valid.")
	}
	if err := h.Service.ResolveCharge(c.Request().Context(), c.Param("id"), body.Outcome, body.Note, middlewares.GetUserID(c)); err != nil {
		return fail(c, err, "Charge belum dapat ditinjau.")
	}
	return utils.Success(c, "Charge sudah ditinjau.", nil)
}

func (h *Handler) Health(c echo.Context) error {
	health, err := h.Service.Repo().Health(c.Request().Context())
	if err != nil {
		return fail(c, err, "Kesehatan sistem belum dapat dimuat.")
	}
	return utils.Success(c, "OK", health)
}

func (h *Handler) Activity(c echo.Context) error {
	page, limit := pageParams(c)
	businessID := c.QueryParam("business_id")
	if businessID != "" && !utils.IsID(businessID) {
		return utils.BadRequest(c, "Bisnis tidak valid.")
	}
	rows, total, err := h.Service.Repo().Activity(c.Request().Context(), businessID, page, limit)
	if err != nil {
		return fail(c, err, "Aktivitas platform belum dapat dimuat.")
	}
	return list(c, rows, page, limit, total)
}

func (h *Handler) Team(c echo.Context) error {
	rows, err := h.Service.Repo().Team(c.Request().Context())
	if err != nil {
		return fail(c, err, "Tim platform belum dapat dimuat.")
	}
	return utils.Success(c, "OK", rows)
}

func (h *Handler) CreateMember(c echo.Context) error {
	var body struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data tidak valid.")
	}
	member, err := h.Service.CreateSuperAdmin(c.Request().Context(), body.Name, body.Email, middlewares.GetUserID(c))
	if err != nil {
		return fail(c, err, "Super admin belum dapat dibuat.")
	}
	return utils.SuccessCreated(c, "Super admin dibuat.", member)
}

func (h *Handler) DeactivateMember(c echo.Context) error {
	member, err := h.Service.DeactivateSuperAdmin(c.Request().Context(), c.Param("id"), middlewares.GetUserID(c))
	if err != nil {
		return fail(c, err, "Super admin belum dapat dinonaktifkan.")
	}
	return utils.Success(c, "Super admin dinonaktifkan.", member)
}
