// Package branding serves business logo uploads and, for local development,
// the stored public assets.
package branding

import (
	"errors"
	"io"
	"net/http"
	"regexp"

	"github.com/labstack/echo/v4"

	"pay-langgan/internal/middlewares"
	svc "pay-langgan/internal/services/branding"
	"pay-langgan/internal/storage"
	"pay-langgan/internal/utils"
)

type Handler struct {
	Service *svc.Service
}

// UploadLogo accepts multipart field "logo" (PNG/JPEG, max 1 MB).
func (h *Handler) UploadLogo(c echo.Context) error {
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, svc.MaxUploadBytes+64<<10)
	header, err := c.FormFile("logo")
	if err != nil {
		return utils.BadRequest(c, "Pilih file logo PNG atau JPG maksimal 1 MB.")
	}
	if header.Size > svc.MaxUploadBytes {
		return utils.BadRequest(c, "Ukuran logo maksimal 1 MB.")
	}
	file, err := header.Open()
	if err != nil {
		return utils.BadRequest(c, "File logo tidak dapat dibaca.")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, svc.MaxUploadBytes+1))
	if err != nil {
		return utils.BadRequest(c, "File logo tidak dapat dibaca.")
	}
	logo, err := h.Service.Upload(c.Request().Context(), middlewares.GetBusinessID(c), middlewares.GetUserID(c), data)
	switch {
	case errors.Is(err, svc.ErrInvalidImage):
		return utils.BadRequest(c, "Logo harus berupa gambar PNG atau JPG maksimal 1 MB.")
	case errors.Is(err, utils.ErrNotFound):
		return utils.NotFound(c, "Bisnis tidak ditemukan.")
	case errors.Is(err, svc.ErrStorageUnavailable):
		return utils.Error(c, http.StatusServiceUnavailable, "Penyimpanan logo belum dikonfigurasi (ASSET_STORAGE dan PUBLIC_ASSET_URL).")
	case err != nil:
		c.Logger().Errorf("logo upload failed: %v", err)
		return utils.Error(c, http.StatusServiceUnavailable, "Logo belum dapat disimpan. Coba lagi beberapa saat lagi.")
	}
	return utils.Success(c, "Logo disimpan", logo)
}

// RemoveLogo clears the business logo.
func (h *Handler) RemoveLogo(c echo.Context) error {
	err := h.Service.Remove(c.Request().Context(), middlewares.GetBusinessID(c), middlewares.GetUserID(c))
	if errors.Is(err, utils.ErrNotFound) {
		return utils.NotFound(c, "Bisnis tidak ditemukan.")
	}
	if err != nil {
		return utils.InternalError(c, "Logo belum dapat dihapus.")
	}
	return utils.Success(c, "Logo dihapus", nil)
}

var logoAsset = regexp.MustCompile(`^logos/[0-9a-f-]{36}/[0-9a-f]{64}\.png$`)

// LocalAsset serves logos from the development store (ASSET_STORAGE=local)
// under /public-assets/. Production uses S3 and never reaches this handler.
func LocalAsset(store *storage.LocalStore) echo.HandlerFunc {
	return func(c echo.Context) error {
		key := c.Param("*")
		if !logoAsset.MatchString(key) {
			return echo.ErrNotFound
		}
		file, err := store.Open(key)
		if err != nil {
			return echo.ErrNotFound
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() > svc.MaxUploadBytes {
			return echo.ErrNotFound
		}
		header := c.Response().Header()
		header.Set("Content-Type", "image/png")
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
		header.Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(c.Response(), c.Request(), info.Name(), info.ModTime(), file)
		return nil
	}
}
