package middlewares

import (
	"strings"

	"github.com/labstack/echo/v4"
	"pay-langgan/internal/utils"
)

type Skipper func(c echo.Context) bool

func JWTAuth(secret string, skipper Skipper) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if skipper(c) {
				return next(c)
			}

			authHeader := c.Request().Header.Get("Authorization")
			if authHeader == "" {
				return utils.Unauthorized(c, "Silakan masuk terlebih dahulu.")
			}

			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || parts[0] != "Bearer" {
				return utils.Unauthorized(c, "Sesi tidak valid. Silakan masuk kembali.")
			}

			claims, err := utils.ParseToken(secret, parts[1])
			if err != nil {
				return utils.Unauthorized(c, "Sesi telah berakhir. Silakan masuk kembali.")
			}

			c.Set("user_id", claims.UserID)
			c.Set("business_id", claims.BusinessID)
			c.Set("email", claims.Email)
			c.Set("role", claims.Role)
			c.Set("password_version", claims.PasswordVersion)
			c.Set("session_id", claims.SessionID)

			return next(c)
		}
	}
}

func GetUserID(c echo.Context) string {
	if uid, ok := c.Get("user_id").(string); ok {
		return uid
	}
	return ""
}

func GetBusinessID(c echo.Context) string {
	if bid, ok := c.Get("business_id").(string); ok {
		return bid
	}
	return ""
}

// GetSessionID returns the token's user_sessions id ("" for a token without one).
func GetSessionID(c echo.Context) string {
	if sid, ok := c.Get("session_id").(string); ok {
		return sid
	}
	return ""
}

func GetRole(c echo.Context) string {
	if role, ok := c.Get("role").(string); ok {
		return role
	}
	return ""
}

func GetEmail(c echo.Context) string {
	if email, ok := c.Get("email").(string); ok {
		return email
	}
	return ""
}
