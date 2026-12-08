package identity

import (
	"context"
	"errors"
	"net/http"
	"time"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	"pay-langgan/internal/services/identity"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

type AuthHandler struct {
	authService *identity.AuthService
}

func NewAuthHandler(authService *identity.AuthService) *AuthHandler {
	return &AuthHandler{authService: authService}
}

const tooManyAttemptsMessage = "Terlalu banyak percobaan. Tunggu beberapa menit lalu coba lagi."

// limited answers a request refused by a rate limit, or one the limit could
// not be checked for. It returns false when the request may continue.
func limited(c echo.Context, allowed bool, err error) (bool, error) {
	if err != nil {
		return true, utils.Error(c, http.StatusServiceUnavailable, "Layanan sedang sibuk. Silakan coba lagi sebentar.")
	}
	if !allowed {
		c.Response().Header().Set("Retry-After", "60")
		return true, utils.Error(c, http.StatusTooManyRequests, tooManyAttemptsMessage)
	}
	return false, nil
}

func (h *AuthHandler) Signup(c echo.Context) error {
	ctx, cancel := context.WithTimeout(c.Request().Context(), 2*time.Second)
	allowed, err := h.authService.AllowSignup(ctx, utils.ClientIP(c.Request()))
	cancel()
	if stop, response := limited(c, allowed, err); stop {
		return response
	}

	var req models.SignupRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	resp, err := h.authService.Signup(req)
	if err != nil {
		switch {
		case errors.Is(err, identity.ErrPasswordLength):
			return utils.BadRequest(c, identity.PasswordLengthMessage)
		case errors.Is(err, utils.ErrBadRequest):
			return utils.BadRequest(c, err.Error())
		case errors.Is(err, utils.ErrConflict):
			return utils.Conflict(c, identity.EmailTakenMessage)
		default:
			return utils.InternalError(c, "Pendaftaran belum dapat diproses. Coba lagi beberapa saat lagi.")
		}
	}

	return c.JSON(http.StatusCreated, models.APIResponse{
		Success: true,
		Message: "Signup success",
		Data:    resp,
	})
}

func (h *AuthHandler) Login(c echo.Context) error {
	var req models.LoginRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}
	ctx, cancel := context.WithTimeout(c.Request().Context(), 2*time.Second)
	allowed, err := h.authService.AllowLogin(ctx, utils.ClientIP(c.Request()), req.Email)
	cancel()
	if stop, response := limited(c, allowed, err); stop {
		return response
	}

	resp, err := h.authService.Login(req)
	if err != nil {
		switch {
		case errors.Is(err, utils.ErrBadRequest):
			return utils.BadRequest(c, err.Error())
		case errors.Is(err, identity.ErrAccessRevoked), errors.Is(err, identity.ErrBusinessSuspended), errors.Is(err, identity.ErrTOTPNotEnrolled):
			return utils.Forbidden(c, err.Error())
		case errors.Is(err, identity.ErrTOTPRequired):
			// 428 tells the login page to ask for the authenticator code.
			return utils.Error(c, http.StatusPreconditionRequired, err.Error())
		case errors.Is(err, identity.ErrTOTPInvalid):
			return utils.Unauthorized(c, err.Error())
		case errors.Is(err, utils.ErrUnauthorized):
			return utils.Unauthorized(c, "Email atau password salah.")
		default:
			return utils.InternalError(c, "Belum dapat masuk. Coba lagi beberapa saat lagi.")
		}
	}

	return utils.Success(c, "Berhasil masuk.", resp)
}

// Logout ends the session of the request's token, or every session of the
// user when the body is {"all": true}.
func (h *AuthHandler) Logout(c echo.Context) error {
	var request struct {
		All bool `json:"all"`
	}
	if c.Request().ContentLength != 0 {
		if err := c.Bind(&request); err != nil {
			return utils.BadRequest(c, "Data keluar tidak valid.")
		}
	}
	err := h.authService.Logout(c.Request().Context(), middlewares.GetUserID(c), middlewares.GetSessionID(c), request.All)
	if err != nil {
		return utils.InternalError(c, "Belum dapat keluar. Coba lagi beberapa saat lagi.")
	}
	if request.All {
		return utils.Success(c, "Anda telah keluar dari semua perangkat.", nil)
	}
	return utils.Success(c, "Anda telah keluar.", nil)
}

func (h *AuthHandler) Me(c echo.Context) error {
	userID := middlewares.GetUserID(c)
	businessID := middlewares.GetBusinessID(c)
	email := middlewares.GetEmail(c)
	role := middlewares.GetRole(c)

	resp, err := h.authService.GetMe(userID, businessID, email, role)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Bisnis tidak ditemukan.")
		}
		return utils.InternalError(c, "Profil belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Profil dimuat.", resp)
}
