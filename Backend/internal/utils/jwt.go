package utils

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type JWTClaims struct {
	UserID          string `json:"user_id"`
	BusinessID      string `json:"business_id"`
	Email           string `json:"email"`
	Role            string `json:"role"`
	PasswordVersion int    `json:"password_version,omitempty"`
	// SessionID is the user_sessions row the token belongs to.
	SessionID string `json:"sid,omitempty"`
	jwt.RegisteredClaims
}

// GenerateToken signs a dashboard token for one user_sessions row. The
// token expires at expiresAt, the session row's expiry.
func GenerateToken(secret string, expiresAt time.Time, sessionID, userID, businessID, email, role string, passwordVersion int) (string, error) {
	claims := JWTClaims{
		UserID:          userID,
		BusinessID:      businessID,
		Email:           email,
		Role:            role,
		PasswordVersion: passwordVersion,
		SessionID:       sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

func ParseToken(secret, tokenString string) (*JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, jwt.ErrSignatureInvalid
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok || !token.Valid {
		return nil, jwt.ErrSignatureInvalid
	}

	return claims, nil
}
