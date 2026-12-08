package identity

import (
	"errors"
	"net/http"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	"pay-langgan/internal/services/billing"
	"pay-langgan/internal/services/identity"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

type BusinessHandler struct {
	businessService *identity.BusinessService
}

func NewBusinessHandler(businessService *identity.BusinessService) *BusinessHandler {
	return &BusinessHandler{businessService: businessService}
}

func (h *BusinessHandler) GetMyBusiness(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)

	business, err := h.businessService.GetMyBusiness(businessID)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Bisnis tidak ditemukan.")
		}
		return utils.InternalError(c, "Data bisnis belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Data bisnis dimuat.", business)
}

func (h *BusinessHandler) UpdateMyBusiness(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)

	var req models.UpdateBusinessRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	err := h.businessService.UpdateMyBusiness(businessID, req)
	if err != nil {
		var copyErr *billing.EmailCopyError
		if errors.As(err, &copyErr) {
			return utils.BadRequest(c, copyErr.Message)
		}
		if errors.Is(err, identity.ErrInvalidLogoURL) {
			return utils.BadRequest(c, "Logo harus diunggah, atau berupa URL HTTPS publik berformat PNG/JPG.")
		}
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Bisnis tidak ditemukan.")
		}
		return utils.InternalError(c, "Data bisnis belum dapat diperbarui. Coba lagi beberapa saat lagi.")
	}

	return c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Message: "Business updated successfully",
	})
}
