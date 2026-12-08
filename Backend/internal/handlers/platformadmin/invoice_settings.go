package platformadmin

import (
	"errors"
	"io"
	"net/http"

	"github.com/labstack/echo/v4"

	"pay-langgan/internal/middlewares"
	brandingsvc "pay-langgan/internal/services/branding"
	adminsvc "pay-langgan/internal/services/platformadmin"
	"pay-langgan/internal/utils"
)

// PlatformInvoiceDocument returns one platform invoice for printing.
func (h *Handler) PlatformInvoiceDocument(c echo.Context) error {
	doc, err := h.Service.PlatformInvoiceDocument(c.Request().Context(), c.Param("id"))
	if err != nil {
		return fail(c, err, "Tagihan belum dapat dimuat.")
	}
	return utils.Success(c, "Tagihan dimuat.", doc)
}

// InvoiceSettings returns PayLanggan's billing identity and invoice design.
func (h *Handler) InvoiceSettings(c echo.Context) error {
	settings, err := h.Service.InvoiceSettings(c.Request().Context())
	if err != nil {
		return fail(c, err, "Tampilan invoice belum dapat dimuat.")
	}
	return utils.Success(c, "Tampilan invoice dimuat.", settings)
}

// UpdateInvoiceSettings saves the billing identity and invoice design.
func (h *Handler) UpdateInvoiceSettings(c echo.Context) error {
	var body adminsvc.InvoiceSettingsInput
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data tidak valid.")
	}
	settings, err := h.Service.UpdateInvoiceSettings(c.Request().Context(), body, middlewares.GetUserID(c))
	if err != nil {
		return fail(c, err, "Tampilan invoice belum dapat disimpan.")
	}
	return utils.Success(c, "Tampilan invoice disimpan.", settings)
}

// UploadPlatformLogo accepts multipart field "logo" (PNG/JPEG, max 1 MB),
// like the business logo upload.
func (h *Handler) UploadPlatformLogo(c echo.Context) error {
	if h.Branding == nil {
		return utils.Error(c, http.StatusServiceUnavailable, "Penyimpanan logo belum dikonfigurasi (ASSET_STORAGE dan PUBLIC_ASSET_URL).")
	}
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, brandingsvc.MaxUploadBytes+64<<10)
	header, err := c.FormFile("logo")
	if err != nil {
		return utils.BadRequest(c, "Pilih file logo PNG atau JPG maksimal 1 MB.")
	}
	if header.Size > brandingsvc.MaxUploadBytes {
		return utils.BadRequest(c, "Ukuran logo maksimal 1 MB.")
	}
	file, err := header.Open()
	if err != nil {
		return utils.BadRequest(c, "File logo tidak dapat dibaca.")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, brandingsvc.MaxUploadBytes+1))
	if err != nil {
		return utils.BadRequest(c, "File logo tidak dapat dibaca.")
	}
	logo, err := h.Branding.Store(c.Request().Context(), brandingsvc.PlatformOwnerID, data)
	switch {
	case errors.Is(err, brandingsvc.ErrInvalidImage):
		return utils.BadRequest(c, "Logo harus berupa gambar PNG atau JPG maksimal 1 MB.")
	case errors.Is(err, brandingsvc.ErrStorageUnavailable):
		return utils.Error(c, http.StatusServiceUnavailable, "Penyimpanan logo belum dikonfigurasi (ASSET_STORAGE dan PUBLIC_ASSET_URL).")
	case err != nil:
		c.Logger().Errorf("platform logo upload failed: %v", err)
		return utils.Error(c, http.StatusServiceUnavailable, "Logo belum dapat disimpan. Coba lagi beberapa saat lagi.")
	}
	if err = h.Service.SetPlatformLogo(c.Request().Context(), logo, middlewares.GetUserID(c)); err != nil {
		return fail(c, err, "Logo belum dapat disimpan.")
	}
	return utils.Success(c, "Logo disimpan", logo)
}

// RemovePlatformLogo clears the logo on platform invoices.
func (h *Handler) RemovePlatformLogo(c echo.Context) error {
	if err := h.Service.RemovePlatformLogo(c.Request().Context(), middlewares.GetUserID(c)); err != nil {
		return fail(c, err, "Logo belum dapat dihapus.")
	}
	return utils.Success(c, "Logo dihapus", nil)
}
