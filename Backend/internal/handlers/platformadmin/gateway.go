package platformadmin

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/services/identity"
	"pay-langgan/internal/services/payment"
	"pay-langgan/internal/services/platformgateway"
	"pay-langgan/internal/utils"
)

// gatewayFail maps gateway errors. A wrong TOTP code is a 400, not a 401,
// so the console does not treat it as an expired session.
func gatewayFail(c echo.Context, err error, fallback string) error {
	var rejected *payment.ErrCredentialsRejected
	switch {
	case errors.Is(err, identity.ErrTOTPRequired), errors.Is(err, identity.ErrTOTPInvalid):
		return utils.BadRequest(c, err.Error())
	case errors.Is(err, identity.ErrTOTPNotEnrolled):
		return utils.Forbidden(c, err.Error())
	case errors.As(err, &rejected):
		return utils.Error(c, http.StatusUnprocessableEntity, rejected.Error())
	}
	return fail(c, err, fallback)
}

// PaymentGateway describes PayLanggan's Xendit key without revealing it.
func (h *Handler) PaymentGateway(c echo.Context) error {
	summary, err := h.Gateway.Summary(c.Request().Context())
	if err != nil {
		return fail(c, err, "Pengaturan gateway belum dapat dimuat.")
	}
	return utils.Success(c, "Pengaturan gateway dimuat.", summary)
}

// SavePaymentGateway stores a new key after a fresh TOTP code.
func (h *Handler) SavePaymentGateway(c echo.Context) error {
	var body platformgateway.Input
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data tidak valid.")
	}
	summary, err := h.Gateway.Save(c.Request().Context(), body, middlewares.GetUserID(c))
	if err != nil {
		return gatewayFail(c, err, "Kunci Xendit belum dapat disimpan.")
	}
	return utils.Success(c, "Kunci Xendit disimpan.", summary)
}

// RemovePaymentGateway deletes the saved key; .env is used again.
func (h *Handler) RemovePaymentGateway(c echo.Context) error {
	var body struct {
		TOTPCode string `json:"totp_code"`
	}
	if err := c.Bind(&body); err != nil {
		return utils.BadRequest(c, "Data tidak valid.")
	}
	summary, err := h.Gateway.Remove(c.Request().Context(), body.TOTPCode, middlewares.GetUserID(c))
	if err != nil {
		return gatewayFail(c, err, "Kunci Xendit belum dapat dihapus.")
	}
	return utils.Success(c, "Kunci Xendit dihapus.", summary)
}
