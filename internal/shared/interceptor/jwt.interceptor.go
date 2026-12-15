package interceptor

import (
	"be-terramesh-auth-service/internal/shared"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	ClientTypeWeb    = "web"
	ClientTypeMobile = "mobile"

	jwtRandomIDBytes = 16 // 16 bytes = 32 hex chars
)

type AccessTokenClaims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

type RefreshTokenClaims struct {
	SessionID  string `json:"sid"`
	ClientType string `json:"typ"`
	jwt.RegisteredClaims
}

func ParseClientType(headerVal string) (string, *shared.AppError) {
	cleaned := strings.ToLower(strings.TrimSpace(headerVal))
	if cleaned == "" {
		return ClientTypeWeb, nil
	}
	if cleaned == ClientTypeWeb || cleaned == ClientTypeMobile {
		return cleaned, nil
	}
	return "", shared.NewBadRequestError(
		"INVALID_CLIENT_TYPE",
		"Header X-Client-Type hanya boleh bernilai 'web' atau 'mobile'",
		nil,
	)
}

func GenerateRandomID() (string, error) {
	b := make([]byte, jwtRandomIDBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("gagal membuat ID acak kriptografis: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func GenerateAccessToken(userUUID, userRole, accessSecret string, ttl time.Duration) (string, string, time.Time, error) {
	jti, err := GenerateRandomID()
	if err != nil {
		return "", "", time.Time{}, err
	}

	normalizedRole := strings.ToUpper(strings.TrimSpace(userRole))
	if normalizedRole == "" {
		normalizedRole = RoleUser
	}

	now := time.Now()
	expiresAt := now.Add(ttl)

	claims := AccessTokenClaims{
		Role: normalizedRole,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userUUID,
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(accessSecret))
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("gagal menandatangani access token: %w", err)
	}

	return signed, jti, expiresAt, nil
}

func VerifyAccessToken(tokenStr, accessSecret string) (*AccessTokenClaims, error) {
	claims := &AccessTokenClaims{}
	parsed, err := jwt.ParseWithClaims(
		tokenStr,
		claims,
		func(token *jwt.Token) (any, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("metode tanda tangan JWT tidak sesuai: %v", token.Header["alg"])
			}
			return []byte(accessSecret), nil
		},
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, shared.ErrExpiredAccessToken
		}
		return nil, shared.ErrInvalidAccessToken
	}

	if !parsed.Valid || claims.Subject == "" || claims.Role == "" || claims.ID == "" || claims.ExpiresAt == nil {
		return nil, shared.ErrInvalidAccessToken
	}

	return claims, nil
}

func GenerateRefreshToken(userUUID, sessionID, clientType, refreshSecret string, ttl time.Duration) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(ttl)

	claims := RefreshTokenClaims{
		SessionID:  sessionID,
		ClientType: clientType,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userUUID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(refreshSecret))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("gagal menandatangani refresh token: %w", err)
	}

	return signed, expiresAt, nil
}

func VerifyRefreshToken(tokenStr, refreshSecret string) (*RefreshTokenClaims, error) {
	claims := &RefreshTokenClaims{}
	parsed, err := jwt.ParseWithClaims(
		tokenStr,
		claims,
		func(token *jwt.Token) (any, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("metode tanda tangan JWT tidak sesuai: %v", token.Header["alg"])
			}
			return []byte(refreshSecret), nil
		},
	)
	if err != nil {
		return nil, shared.ErrInvalidRefreshToken
	}

	if !parsed.Valid || claims.Subject == "" || claims.SessionID == "" || claims.ClientType == "" {
		return nil, shared.ErrInvalidRefreshToken
	}

	return claims, nil
}
