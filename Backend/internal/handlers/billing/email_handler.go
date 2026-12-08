package billing

import (
	"encoding/json"
	"errors"
	"github.com/labstack/echo/v4"
	"html"
	"log/slog"
	"mime"
	"net/http"
	"pay-langgan/internal/config"
	"pay-langgan/internal/middlewares"
	svc "pay-langgan/internal/services/billing"
	"pay-langgan/internal/services/delivery"
	payment "pay-langgan/internal/services/payment"
	"pay-langgan/internal/utils"
	"strings"
	"time"
)

type EmailHandler struct {
	Invoice  *svc.InvoiceService
	Checkout *payment.CheckoutService
	Config   *config.Config
}

func (h *EmailHandler) AppearancePreview(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 2<<20)
	var request struct {
		Settings json.RawMessage `json:"settings"`
		Kind     string          `json:"kind"`
	}
	if err := c.Bind(&request); err != nil || len(request.Settings) == 0 || string(request.Settings) == "null" {
		return utils.BadRequest(c, "Pengaturan preview tidak valid.")
	}
	if request.Kind == "" {
		request.Kind = "invoice_issued"
	}
	if !svc.ValidPreviewKind(request.Kind) {
		return utils.BadRequest(c, "Jenis preview tidak valid.")
	}
	var name string
	var ignored json.RawMessage
	if err := h.Invoice.EmailSettings(c.Request().Context(), middlewares.GetBusinessID(c), &name, &ignored); err != nil {
		return emailError(c, err)
	}
	preview, err := svc.PreviewInvoiceAppearance(c.Request().Context(), name, request.Settings, request.Kind, h.Config, time.Now().UTC())
	if err != nil {
		logPreviewError(c, "invoice appearance preview failed", err, "kind", request.Kind)
		if rendererDown(err) {
			return rendererUnavailable(c)
		}
		return utils.BadRequest(c, "Preview belum dapat dibuat. Periksa pengaturan invoice.")
	}
	return utils.Success(c, "Pratinjau tampilan invoice", preview)
}

func (h *EmailHandler) Status(c echo.Context) error {
	id, e := utils.ParseID(c.Param("id"))
	if e != nil {
		return utils.BadRequest(c, "ID invoice tidak valid.")
	}
	result, e := h.Invoice.EmailStatus(c.Request().Context(), id, middlewares.GetBusinessID(c))
	if e != nil {
		return emailError(c, e)
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return utils.Success(c, "Status email", map[string]interface{}{"delivery": result, "mode": h.Config.EmailDeliveryMode})
}
func (h *EmailHandler) Queue(c echo.Context) error {
	if h.Config.EmailDeliveryMode == "disabled" {
		return utils.BadRequest(c, "Pengiriman email invoice belum aktif.")
	}
	id, e := utils.ParseID(c.Param("id"))
	if e != nil {
		return utils.BadRequest(c, "ID invoice tidak valid.")
	}
	result, e := h.Invoice.QueueEmail(c.Request().Context(), id, middlewares.GetBusinessID(c), middlewares.GetUserID(c))
	if e != nil {
		return emailError(c, e)
	}
	return utils.Success(c, "Email invoice masuk antrean.", map[string]interface{}{"delivery": result, "mode": h.Config.EmailDeliveryMode})
}

// rendererDown reports whether the React email renderer could not be reached.
func rendererDown(e error) bool {
	code, _ := delivery.Classify(e)
	return code == "renderer_unavailable"
}

// logPreviewError records why a dashboard preview could not be rendered; the
// response itself only carries a short message. A renderer that is not
// running is a warning (the user is told to retry), anything else an error.
func logPreviewError(c echo.Context, msg string, err error, attrs ...any) {
	attrs = append(attrs, "business_id", middlewares.GetBusinessID(c),
		"request_id", c.Response().Header().Get(echo.HeaderXRequestID), "error", err)
	if rendererDown(err) {
		slog.Warn(msg, attrs...)
		return
	}
	slog.Error(msg, attrs...)
}

func rendererUnavailable(c echo.Context) error {
	return utils.Error(c, http.StatusServiceUnavailable, "Layanan render email belum berjalan. Coba lagi beberapa saat lagi.")
}

func emailError(c echo.Context, e error) error {
	if errors.Is(e, utils.ErrNotFound) {
		return utils.NotFound(c, "Invoice tidak ditemukan.")
	}
	if errors.Is(e, svc.ErrInvoiceNotPending) {
		return utils.Conflict(c, "Invoice sudah lunas atau dibatalkan, jadi email tagihan tidak dikirim.")
	}
	if rendererDown(e) {
		return rendererUnavailable(c)
	}
	if errors.Is(e, utils.ErrBadRequest) {
		return utils.BadRequest(c, "Alamat email pelanggan belum diisi atau tidak valid.")
	}
	return utils.InternalError(c, "Gagal memproses email invoice.")
}

// previewLink stands in for the customer's invoice link in dashboard
// previews, so a preview never exposes a live bearer token.
const previewLink = "https://paylanggan.example/invoice-contoh"

func (h *EmailHandler) Preview(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	id, e := utils.ParseID(c.Param("id"))
	if e != nil {
		return utils.BadRequest(c, "ID invoice tidak valid.")
	}
	biz := middlewares.GetBusinessID(c)
	inv, e := h.Invoice.GetDetail(id, biz)
	if e != nil {
		return emailError(c, e)
	}
	var name string
	var raw json.RawMessage
	e = h.Invoice.EmailPreviewSettings(c.Request().Context(), id, biz, &name, &inv.CustomerName, &raw)
	if e != nil {
		return emailError(c, e)
	}
	prepared, warning, e := svc.PrepareInvoiceEmailAppearance(raw, h.Config)
	if e != nil {
		logPreviewError(c, "invoice email preview appearance failed", e, "invoice_id", id)
		return emailError(c, e)
	}
	recipient := ""
	if inv.CustomerEmail != nil {
		recipient = *inv.CustomerEmail
	}
	rendered, e := svc.RenderInvoiceEmail(c.Request().Context(), h.Config, svc.KindInvoiceIssued, inv, name, recipient, prepared, previewLink, svc.InvoiceRenderOptions{})
	if e != nil {
		logPreviewError(c, "invoice email preview failed", e, "invoice_id", id)
		return emailError(c, e)
	}
	return utils.Success(c, "Pratinjau email", map[string]string{"subject": rendered.Subject, "html": rendered.HTML, "logo_warning": warning})
}
func (h *EmailHandler) Public(c echo.Context) error {
	id, biz, raw, e := h.Invoice.PublicEmailInvoice(c.Request().Context(), c.Param("token"))
	if e != nil {
		return utils.NotFound(c, "Tautan invoice tidak tersedia.")
	}
	inv, e := h.Invoice.GetDetail(id, biz)
	if e != nil {
		return emailError(c, e)
	}
	var name string
	var ignored json.RawMessage
	if e = h.Invoice.EmailSettings(c.Request().Context(), biz, &name, &ignored); e != nil {
		return emailError(c, e)
	}
	prepared, _, e := svc.PrepareInvoiceEmailAppearance(raw, h.Config)
	if e != nil {
		return emailError(c, e)
	}
	// The token was just resolved to a delivery, so it is a plain base64url
	// value; it is escaped anyway because it ends up in HTML attributes.
	token := html.EscapeString(c.Param("token"))
	actions := map[string]string{"downloadPath": "/api/v1/invoice-emails/" + token + "/download"}
	if inv.Status == "pending" {
		actions["checkoutPath"] = "/api/v1/invoice-emails/" + token + "/checkout"
	}
	recipient := ""
	if inv.CustomerEmail != nil {
		recipient = *inv.CustomerEmail
	}
	rendered, e := svc.RenderInvoiceEmail(c.Request().Context(), h.Config, svc.KindInvoiceIssued, inv, name, recipient, prepared, "", svc.InvoiceRenderOptions{PublicActions: actions})
	if e != nil {
		return emailError(c, e)
	}
	body := rendered.HTML
	c.Response().Header().Set("Cache-Control", "no-store")
	c.Response().Header().Set("Referrer-Policy", "no-referrer")
	c.Response().Header().Set("Content-Security-Policy", "default-src 'none'; img-src https: data:; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
	return c.HTML(http.StatusOK, body)
}

// Download applies the same token expiry and invoice ownership checks as Public.
func (h *EmailHandler) Download(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	c.Response().Header().Set("Referrer-Policy", "no-referrer")
	id, biz, raw, err := h.Invoice.PublicEmailInvoice(c.Request().Context(), c.Param("token"))
	if err != nil {
		return utils.NotFound(c, "Tautan invoice tidak tersedia.")
	}
	inv, err := h.Invoice.GetDetail(id, biz)
	if err != nil {
		return emailError(c, err)
	}
	var name string
	var ignored json.RawMessage
	if err = h.Invoice.EmailSettings(c.Request().Context(), biz, &name, &ignored); err != nil {
		return emailError(c, err)
	}
	document, err := svc.RenderInvoicePDF(inv, name, raw)
	if err != nil {
		return utils.InternalError(c, "PDF invoice belum dapat dibuat. Silakan coba lagi.")
	}
	c.Response().Header().Set("X-Content-Type-Options", "nosniff")
	filename := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, inv.InvoiceNumber)
	c.Response().Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename + ".pdf"}))
	return c.Blob(http.StatusOK, "application/pdf", document)
}
func (h *EmailHandler) Pay(c echo.Context) error {
	id, biz, _, e := h.Invoice.PublicEmailInvoice(c.Request().Context(), c.Param("token"))
	if e != nil {
		return utils.NotFound(c, "Tautan invoice tidak tersedia.")
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	inv, e := h.Invoice.GetDetail(id, biz)
	if e != nil {
		return emailError(c, e)
	}
	if inv.Status != "pending" {
		return c.String(http.StatusConflict, payLinkClosedMessage(inv.Status))
	}
	link, e := h.Checkout.CreateLink(c.Request().Context(), id, biz)
	if e != nil {
		return c.String(http.StatusConflict, "Pembayaran belum dapat dibuka. Jika pembayaran sudah dimulai, lanjutkan dari halaman pembayaran sebelumnya atau hubungi bisnis.")
	}
	return c.Redirect(http.StatusSeeOther, link.CheckoutURL)
}

// payLinkClosedMessage tells the customer why the payment link in an email no
// longer opens a checkout: the invoice is no longer waiting for payment.
func payLinkClosedMessage(status string) string {
	switch status {
	case "paid":
		return "Tagihan ini sudah lunas. Tidak ada yang perlu dibayar lagi."
	case "cancelled":
		return "Tagihan ini sudah dibatalkan, jadi tidak perlu dibayar. Hubungi bisnis bila ada pertanyaan."
	default:
		return "Tagihan ini tidak lagi menunggu pembayaran. Hubungi bisnis bila ada pertanyaan."
	}
}
