package payment

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"pay-langgan/internal/middlewares"
	paymentservice "pay-langgan/internal/services/payment"
	"pay-langgan/internal/utils"
)

type MerchantIntegrationHandler struct {
	service *paymentservice.MerchantIntegrationService
}

func NewMerchantIntegrationHandler(service *paymentservice.MerchantIntegrationService) *MerchantIntegrationHandler {
	return &MerchantIntegrationHandler{service: service}
}

func (h *MerchantIntegrationHandler) CreateKey(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	var body struct {
		Name string `json:"name"`
	}
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}
	key, err := h.service.CreateKey(c.Request().Context(), middlewares.GetBusinessID(c), body.Name)
	if err != nil {
		return merchantError(c, err)
	}
	return utils.SuccessCreated(c, "Kunci integrasi dibuat. Simpan sekarang karena tidak akan ditampilkan lagi.", key)
}

func (h *MerchantIntegrationHandler) ListKeys(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	keys, err := h.service.ListKeys(c.Request().Context(), middlewares.GetBusinessID(c))
	if err != nil {
		return merchantError(c, err)
	}
	return utils.Success(c, "Daftar kunci integrasi dimuat.", keys)
}

func (h *MerchantIntegrationHandler) RevokeKey(c echo.Context) error {
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID kunci tidak valid.")
	}
	revoked, err := h.service.RevokeKey(c.Request().Context(), middlewares.GetBusinessID(c), id)
	if err != nil {
		return merchantError(c, err)
	}
	if !revoked {
		return utils.NotFound(c, "Kunci integrasi tidak ditemukan.")
	}
	return utils.Success(c, "Kunci integrasi dicabut.", map[string]bool{"revoked": true})
}

func (h *MerchantIntegrationHandler) businessFromKey(c echo.Context) (string, error) {
	authorization := strings.TrimSpace(c.Request().Header.Get("Authorization"))
	if !strings.HasPrefix(authorization, "Bearer ") {
		return "", utils.ErrUnauthorized
	}
	return h.service.Authenticate(c.Request().Context(), strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer ")))
}

func (h *MerchantIntegrationHandler) CreateOrder(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	businessID, err := h.businessFromKey(c)
	if err != nil {
		return merchantError(c, err)
	}
	var request paymentservice.MerchantOrderRequest
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 8<<10)
	if err := c.Bind(&request); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}
	order, err := h.service.CreateOrder(c.Request().Context(), businessID, request)
	if err != nil {
		return merchantError(c, err)
	}
	return utils.SuccessCreated(c, "Pesanan dibuat.", order)
}

func (h *MerchantIntegrationHandler) GetOrder(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	businessID, err := h.businessFromKey(c)
	if err != nil {
		return merchantError(c, err)
	}
	order, err := h.service.GetOrder(c.Request().Context(), businessID, c.Param("reference"))
	if err != nil {
		return merchantError(c, err)
	}
	return utils.Success(c, "Pesanan dimuat.", order)
}

func (h *MerchantIntegrationHandler) CreateEmbedSite(c echo.Context) error {
	var body paymentservice.CreateEmbedSiteRequest
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 8<<10)
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}
	site, err := h.service.CreateEmbedSite(c.Request().Context(), middlewares.GetBusinessID(c), body)
	if err != nil {
		return merchantError(c, err)
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return utils.SuccessCreated(c, "Situs embed dibuat.", site)
}

func (h *MerchantIntegrationHandler) ListEmbedSites(c echo.Context) error {
	sites, err := h.service.ListEmbedSites(c.Request().Context(), middlewares.GetBusinessID(c))
	if err != nil {
		return merchantError(c, err)
	}
	return utils.Success(c, "Daftar situs embed dimuat.", sites)
}

func (h *MerchantIntegrationHandler) RevokeEmbedSite(c echo.Context) error {
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID website tidak valid.")
	}
	revoked, err := h.service.RevokeEmbedSite(c.Request().Context(), middlewares.GetBusinessID(c), id)
	if err != nil {
		return merchantError(c, err)
	}
	if !revoked {
		return utils.NotFound(c, "Website tidak ditemukan.")
	}
	return utils.Success(c, "Situs embed dicabut.", map[string]bool{"revoked": true})
}

func (h *MerchantIntegrationHandler) UpdateEmbedSite(c echo.Context) error {
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID website tidak valid.")
	}
	var body struct {
		Origin string `json:"origin"`
	}
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 8<<10)
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}
	site, err := h.service.UpdateEmbedSiteOrigin(c.Request().Context(), middlewares.GetBusinessID(c), id, body.Origin)
	if errors.Is(err, utils.ErrNotFound) {
		return utils.NotFound(c, "Website tidak ditemukan.")
	}
	if err != nil {
		return merchantError(c, err)
	}
	return utils.Success(c, "Situs embed diperbarui.", site)
}

// PingEmbedSite is called by paylanggan.js once per page view. It is public
// and answers without a body, so it never reveals anything about the business.
// The body is sent as text/plain (navigator.sendBeacon) to avoid a preflight.
// embedRefusal counts one request per minute against the visitor's IP and
// the embed site, with the given limits. It returns 0 when the request may
// continue, otherwise the status to answer with. kind keeps each endpoint's
// buckets apart; "" is the order endpoint, whose keys predate the others.
func (h *MerchantIntegrationHandler) embedRefusal(c echo.Context, kind string, ipLimit, siteLimit int) int {
	ctx, cancel := context.WithTimeout(c.Request().Context(), 2*time.Second)
	defer cancel()
	for _, bucket := range []struct {
		key   string
		limit int
	}{
		{kind + "ip:" + utils.ClientIP(c.Request()), ipLimit}, {kind + "site:" + c.Param("site"), siteLimit},
	} {
		allowed, err := h.service.AllowEmbedRequest(ctx, bucket.key, bucket.limit)
		if err != nil {
			return http.StatusServiceUnavailable
		}
		if !allowed {
			c.Response().Header().Set("Retry-After", "60")
			return http.StatusTooManyRequests
		}
	}
	return 0
}

// embedLimit is embedRefusal for endpoints that answer with a message.
func (h *MerchantIntegrationHandler) embedLimit(c echo.Context, kind string, ipLimit, siteLimit int) (bool, error) {
	switch h.embedRefusal(c, kind, ipLimit, siteLimit) {
	case 0:
		return false, nil
	case http.StatusTooManyRequests:
		return true, utils.Error(c, http.StatusTooManyRequests, "Terlalu banyak permintaan. Tunggu sebentar lalu coba lagi.")
	default:
		return true, utils.Error(c, http.StatusServiceUnavailable, "Layanan sedang sibuk. Silakan coba lagi sebentar.")
	}
}

func (h *MerchantIntegrationHandler) PingEmbedSite(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	// A ping only marks the install as seen, so a refused one is harmless;
	// the limit stops it being used to load the database. Like every other
	// ping answer, a refusal has no body.
	if status := h.embedRefusal(c, "ping:", 10, 120); status != 0 {
		return c.NoContent(status)
	}
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 1<<10)
	raw, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return c.NoContent(http.StatusRequestEntityTooLarge)
	}
	var body struct {
		Buttons int `json:"buttons"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &body) != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx, cancel := context.WithTimeout(c.Request().Context(), 2*time.Second)
	defer cancel()
	_, err = h.service.RecordEmbedPing(ctx, c.Param("site"), c.Request().Header.Get("Origin"), body.Buttons)
	switch {
	case err == nil:
		return c.NoContent(http.StatusNoContent)
	case errors.Is(err, paymentservice.ErrEmbedOriginMismatch):
		return c.NoContent(http.StatusForbidden)
	case errors.Is(err, utils.ErrNotFound):
		return c.NoContent(http.StatusNotFound)
	default:
		slog.Error("embed ping failed", "error", err)
		return c.NoContent(http.StatusServiceUnavailable)
	}
}

func (h *MerchantIntegrationHandler) CreateEmbedOrder(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	if stop, response := h.embedLimit(c, "", 20, 120); stop {
		return response
	}
	var body paymentservice.EmbedOrderRequest
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 8<<10)
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}
	order, err := h.service.CreateEmbedOrder(c.Request().Context(), c.Param("site"), c.Request().Header.Get("Origin"), body)
	if err != nil {
		return merchantError(c, err)
	}
	return utils.SuccessCreated(c, "Pesanan dibuat.", order)
}

func (h *MerchantIntegrationHandler) PreviewEmbedPlan(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	if stop, response := h.embedLimit(c, "preview:", 60, 600); stop {
		return response
	}
	// Trying coupon codes has its own, tighter budget so the preview cannot
	// be used to guess them; every unusable code gets the same answer.
	if c.QueryParam("coupon_code") != "" {
		if stop, response := h.embedLimit(c, "coupon:", 10, 100); stop {
			return response
		}
	}
	var options []paymentservice.CheckoutAddOn
	raw := c.QueryParam("add_ons")
	if len(raw) > 4096 {
		return utils.BadRequest(c, "Pilihan add-on tidak valid.")
	}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &options); err != nil {
			return utils.BadRequest(c, "Pilihan add-on tidak valid.")
		}
	}
	preview, err := h.service.QuoteEmbedPlan(c.Request().Context(), c.Param("site"), c.Param("plan"), options, c.QueryParam("coupon_code"))
	if err != nil {
		return merchantError(c, err)
	}
	return utils.Success(c, "Pratinjau paket", preview)
}

func merchantError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, utils.ErrUnauthorized):
		return utils.Unauthorized(c, "Kunci integrasi tidak valid.")
	case errors.Is(err, utils.ErrForbidden):
		return utils.Forbidden(c, err.Error())
	case errors.Is(err, utils.ErrBadRequest):
		return utils.BadRequest(c, err.Error())
	case errors.Is(err, utils.ErrNotFound):
		return utils.NotFound(c, "Pesanan atau plan tidak ditemukan.")
	case errors.Is(err, utils.ErrConflict):
		return utils.Conflict(c, err.Error())
	default:
		slog.Error("merchant integration request failed", "error", err)
		return utils.InternalError(c, "Permintaan belum dapat diproses. Coba lagi beberapa saat lagi.")
	}
}
