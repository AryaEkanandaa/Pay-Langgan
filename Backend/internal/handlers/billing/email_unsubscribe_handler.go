package billing

import (
	"bytes"
	"errors"
	"html/template"
	"net/http"

	"github.com/labstack/echo/v4"

	svc "pay-langgan/internal/services/billing"
	"pay-langgan/internal/utils"
)

// The unsubscribe page is a small server-rendered page: mail clients POST to
// the same address for one-click unsubscribe (RFC 8058), and a person who
// opens the link sees a confirmation button first, so link scanners that
// only GET the page never unsubscribe anyone.
var unsubscribePage = template.Must(template.New("unsubscribe").Parse(`<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="color-scheme" content="light dark"><meta name="robots" content="noindex">
<title>{{.Title}}</title>
<style>
body{margin:0;min-height:100vh;display:grid;place-items:center;background:#eef1f8;font-family:Arial,Helvetica,sans-serif;color:#172033}
main{box-sizing:border-box;width:min(460px,calc(100% - 32px));background:#fff;border-radius:12px;padding:32px;box-shadow:0 10px 30px rgba(23,32,51,.08)}
h1{margin:0 0 12px;font-size:22px}p{margin:0 0 12px;line-height:1.55;font-size:14px;color:#3b4660}
button{margin-top:8px;border:0;border-radius:8px;background:#3B4EFF;color:#fff;font:700 14px Arial,sans-serif;padding:12px 18px;cursor:pointer}
.muted{font-size:12px;color:#64708a}
@media (prefers-color-scheme:dark){body{background:#0f1420;color:#e6e9f2}main{background:#171d2b;box-shadow:none}p{color:#c3c9d8}.muted{color:#97a0b5}}
</style></head><body><main>
<h1>{{.Title}}</h1>
{{if .Done}}<p>Email pengingat dari {{.Business}} untuk {{.Recipient}} tidak akan dikirim lagi.</p>
<p class="muted">Invoice, bukti pembayaran, dan pemberitahuan pembayaran tetap dikirim. Hubungi {{.Business}} bila ingin menerima pengingat lagi.</p>
{{else}}<p>Hentikan email pengingat (trial segera berakhir dan invoice jatuh tempo) dari {{.Business}} untuk {{.Recipient}}?</p>
<p class="muted">Invoice, bukti pembayaran, dan pemberitahuan pembayaran tetap dikirim.</p>
<form method="post"><button type="submit">Berhenti menerima pengingat</button></form>{{end}}
</main></body></html>`))

func (h *EmailHandler) unsubscribeID(c echo.Context) (string, bool) {
	return svc.ParseUnsubscribeToken(h.Config.JWTSecret, c.Param("token"))
}

func (h *EmailHandler) renderUnsubscribe(c echo.Context, status int, target svc.UnsubscribeTarget, done bool) error {
	title := "Berhenti menerima pengingat"
	if done {
		title = "Pengingat dihentikan"
	}
	var page bytes.Buffer
	err := unsubscribePage.Execute(&page, map[string]any{"Title": title, "Done": done, "Business": target.Business, "Recipient": svc.MaskEmail(target.Recipient)})
	if err != nil {
		return utils.InternalError(c, "Halaman belum dapat ditampilkan.")
	}
	header := c.Response().Header()
	header.Set("Cache-Control", "no-store")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
	return c.HTMLBlob(status, page.Bytes())
}

func unsubscribeError(c echo.Context, err error) error {
	if errors.Is(err, utils.ErrNotFound) {
		return utils.NotFound(c, "Tautan berhenti berlangganan tidak valid.")
	}
	return utils.InternalError(c, "Permintaan belum dapat diproses. Coba lagi nanti.")
}

// UnsubscribePage shows the confirmation for a reminder unsubscribe link.
func (h *EmailHandler) UnsubscribePage(c echo.Context) error {
	id, ok := h.unsubscribeID(c)
	if !ok {
		return utils.NotFound(c, "Tautan berhenti berlangganan tidak valid.")
	}
	target, err := h.Invoice.ReminderUnsubscribeTarget(c.Request().Context(), id)
	if err != nil {
		return unsubscribeError(c, err)
	}
	return h.renderUnsubscribe(c, http.StatusOK, target, target.OptedOut)
}

// Unsubscribe stops reminder emails (one-click POST from mail clients or the
// confirmation form).
func (h *EmailHandler) Unsubscribe(c echo.Context) error {
	id, ok := h.unsubscribeID(c)
	if !ok {
		return utils.NotFound(c, "Tautan berhenti berlangganan tidak valid.")
	}
	target, err := h.Invoice.UnsubscribeReminders(c.Request().Context(), id)
	if err != nil {
		return unsubscribeError(c, err)
	}
	return h.renderUnsubscribe(c, http.StatusOK, target, true)
}
