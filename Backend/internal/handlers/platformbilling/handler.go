package platformbilling

import (
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"
	"pay-langgan/internal/middlewares"
	service "pay-langgan/internal/services/platformbilling"
	"pay-langgan/internal/utils"
)

type Handler struct{ Service *service.Service }

func (h *Handler) Plan(c echo.Context) error {
	plan, err := h.Service.CurrentPlan(c.Request().Context(), middlewares.GetBusinessID(c))
	if err != nil {
		return handleError(c, err)
	}
	return utils.Success(c, "Paket PayLanggan", plan)
}

// PublicPlans lists the active plans for the landing page. It needs no
// sign-in and is cached briefly by browsers.
func (h *Handler) PublicPlans(c echo.Context) error {
	items, err := h.Service.PublicPlans(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	c.Response().Header().Set("Cache-Control", "public, max-age=300")
	return utils.Success(c, "Paket PayLanggan dimuat.", items)
}

// Reconsent records the admin's agreement to a new plan price for auto-debit.
func (h *Handler) Reconsent(c echo.Context) error {
	var body struct {
		Consent bool `json:"auto_renew_consent"`
	}
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}
	item, err := h.Service.Reconsent(c.Request().Context(), middlewares.GetBusinessID(c), middlewares.GetUserID(c), body.Consent)
	if err != nil {
		return handleError(c, err)
	}
	return utils.Success(c, "Persetujuan harga baru disimpan.", item)
}

func (h *Handler) Status(c echo.Context) error {
	item, err := h.Service.Status(c.Request().Context(), middlewares.GetBusinessID(c))
	if err != nil {
		return handleError(c, err)
	}
	return utils.Success(c, "Langganan PayLanggan dimuat.", item)
}

// Access tells every member of the business where it stands with PayLanggan,
// without any price, so the dashboard can show a trial, grace or inactive
// banner to sales and finance too.
func (h *Handler) Access(c echo.Context) error {
	item, err := h.Service.Status(c.Request().Context(), middlewares.GetBusinessID(c))
	if err != nil {
		return handleError(c, err)
	}
	return utils.Success(c, "Status akses PayLanggan dimuat.", map[string]any{
		"status": item.Status, "trial_ends_at": item.TrialEndsAt, "grace_ends_at": item.GraceEndsAt,
	})
}

func (h *Handler) Invoices(c echo.Context) error {
	items, err := h.Service.Invoices(c.Request().Context(), middlewares.GetBusinessID(c))
	if err != nil {
		return handleError(c, err)
	}
	return utils.Success(c, "Tagihan PayLanggan dimuat.", items)
}

// InvoiceDocument returns one invoice with PayLanggan's billing identity, for printing.
func (h *Handler) InvoiceDocument(c echo.Context) error {
	doc, err := h.Service.InvoiceDocument(c.Request().Context(), middlewares.GetBusinessID(c), c.Param("id"))
	if errors.Is(err, utils.ErrNotFound) {
		return utils.NotFound(c, "Tagihan tidak ditemukan.")
	}
	if err != nil {
		c.Logger().Error(err)
		return utils.InternalError(c, "Tagihan belum dapat dimuat.")
	}
	return utils.Success(c, "Tagihan PayLanggan dimuat.", doc)
}

func (h *Handler) Start(c echo.Context) error {
	var body struct {
		Consent bool `json:"auto_renew_consent"`
	}
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}
	item, err := h.Service.Start(c.Request().Context(), middlewares.GetBusinessID(c), middlewares.GetUserID(c), body.Consent)
	if err != nil {
		return handleError(c, err)
	}
	item.Simulated = h.Service.Simulating()
	c.Response().Header().Set("Cache-Control", "no-store")
	return utils.SuccessCreated(c, "Checkout langganan PayLanggan dibuat.", item)
}

func (h *Handler) Resume(c echo.Context) error {
	item, err := h.Service.Resume(c.Request().Context(), middlewares.GetBusinessID(c))
	if err != nil {
		return handleError(c, err)
	}
	item.Simulated = h.Service.Simulating()
	c.Response().Header().Set("Cache-Control", "no-store")
	return utils.Success(c, "Checkout langganan PayLanggan dilanjutkan.", item)
}

// SimulatePayment finishes the active checkout without a card. It answers 404
// unless simulation was enabled at startup (mock Xendit outside production).
func (h *Handler) SimulatePayment(c echo.Context) error {
	if err := h.Service.SimulatePayment(c.Request().Context(), middlewares.GetBusinessID(c)); err != nil {
		return handleError(c, err)
	}
	return utils.Success(c, "Simulasi pembayaran PayLanggan selesai.", nil)
}

func (h *Handler) Cancel(c echo.Context) error {
	if err := h.Service.Cancel(c.Request().Context(), middlewares.GetBusinessID(c), middlewares.GetUserID(c)); err != nil {
		return handleError(c, err)
	}
	return utils.Success(c, "Langganan PayLanggan dibatalkan.", nil)
}

func (h *Handler) ResumeRenewal(c echo.Context) error {
	var body struct {
		Consent bool `json:"auto_renew_consent"`
	}
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}
	item, err := h.Service.ResumeRenewal(c.Request().Context(), middlewares.GetBusinessID(c), middlewares.GetUserID(c), body.Consent)
	if err != nil {
		return handleError(c, err)
	}
	return utils.Success(c, "Perpanjangan otomatis diaktifkan kembali.", item)
}

func (h *Handler) Webhook(c echo.Context) error {
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 1<<20)
	body, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return utils.BadRequest(c, "Isi webhook tidak valid.")
	}
	if err = h.Service.Webhook(c.Request().Context(), c.Request().Header.Get("x-callback-token"), body); err != nil {
		return handleError(c, err)
	}
	return utils.Success(c, "Webhook diterima.", nil)
}

func handleError(c echo.Context, err error) error {
	switch {
	case service.RenewalConflict(err):
		return utils.Conflict(c, err.Error())
	case errors.Is(err, utils.ErrBadRequest):
		return utils.BadRequest(c, err.Error())
	case errors.Is(err, utils.ErrUnauthorized):
		return utils.Unauthorized(c, "Token webhook tidak valid.")
	case errors.Is(err, utils.ErrNotFound):
		return utils.NotFound(c, "Pembayaran tidak ditemukan.")
	case errors.Is(err, utils.ErrConflict):
		return utils.Conflict(c, err.Error())
	default:
		slog.Error("platform billing failed", "error", err)
		return utils.InternalError(c, "Pembayaran langganan PayLanggan belum dapat diproses. Coba lagi beberapa saat lagi.")
	}
}
