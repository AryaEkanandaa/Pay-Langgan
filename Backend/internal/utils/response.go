package utils

import (
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/labstack/echo/v4"
	"pay-langgan/internal/models"
)

func Success(c echo.Context, message string, data interface{}) error {
	return c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Message: message,
		Data:    data,
	})
}

func SuccessCreated(c echo.Context, message string, data interface{}) error {
	return c.JSON(http.StatusCreated, models.APIResponse{
		Success: true,
		Message: message,
		Data:    data,
	})
}

func SuccessList(c echo.Context, message string, data interface{}, meta *models.Pagination) error {
	return c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Message: message,
		Data:    data,
		Meta:    meta,
	})
}

func Error(c echo.Context, status int, message string) error {
	return c.JSON(status, models.APIResponse{
		Success: false,
		Message: PublicMessage(message),
	})
}

// sentinelMessages are the texts of the shared error values, with the
// Indonesian sentence shown when one reaches a response on its own.
var sentinelMessages = []struct{ prefix, alone string }{
	{ErrBadRequest.Error(), "Data tidak valid."},
	{ErrNotFound.Error(), "Data tidak ditemukan."},
	{ErrConflict.Error(), "Data sudah ada."},
	{ErrUnauthorized.Error(), "Sesi tidak valid. Silakan masuk kembali."},
	{ErrForbidden.Error(), "Anda tidak punya akses untuk tindakan ini."},
	{ErrInternalServer.Error(), "Terjadi kesalahan di server. Coba lagi nanti."},
}

// PublicMessage turns an error text into the sentence shown to people: the
// "bad request: " style prefixes added by wrapping are removed, a bare
// sentinel becomes an Indonesian sentence, and the first letter is capitalised.
func PublicMessage(message string) string {
	message = strings.TrimSpace(message)
	for stripped := true; stripped; {
		stripped = false
		for _, sentinel := range sentinelMessages {
			if message == sentinel.prefix {
				return sentinel.alone
			}
			if rest, ok := strings.CutPrefix(message, sentinel.prefix+": "); ok {
				message = strings.TrimSpace(rest)
				stripped = true
			}
		}
	}
	if message == "" {
		return "Terjadi kesalahan. Coba lagi."
	}
	first, size := utf8.DecodeRuneInString(message)
	return string(unicode.ToUpper(first)) + message[size:]
}

func BadRequest(c echo.Context, message string) error {
	return Error(c, http.StatusBadRequest, message)
}

func Unauthorized(c echo.Context, message string) error {
	return Error(c, http.StatusUnauthorized, message)
}

func Forbidden(c echo.Context, message string) error {
	return Error(c, http.StatusForbidden, message)
}

func NotFound(c echo.Context, message string) error {
	return Error(c, http.StatusNotFound, message)
}

func Conflict(c echo.Context, message string) error {
	return Error(c, http.StatusConflict, message)
}

func InternalError(c echo.Context, message string) error {
	return Error(c, http.StatusInternalServerError, message)
}
