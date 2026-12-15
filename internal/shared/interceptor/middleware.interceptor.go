package interceptor

import (
	"be-terramesh-auth-service/internal/shared"
	"context"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	ContextUserIDKey   = "user_id"
	ContextUserRoleKey = "user_role"
	ContextTokenJTIKey = "token_jti"
	ContextTokenExpKey = "token_exp"
)

type TokenBlacklistChecker interface {
	IsAccessTokenBlacklisted(ctx context.Context, jti string) (bool, error)
}

func ExtractBearerToken(authHeader string) string {
	trimmed := strings.TrimSpace(authHeader)
	if trimmed == "" {
		return ""
	}
	parts := strings.Fields(trimmed)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

func VerifyTokenMiddleware(accessSecret string, blacklistChecker TokenBlacklistChecker) gin.HandlerFunc {
	return func(c *gin.Context) {
		rawToken := ExtractBearerToken(c.GetHeader("Authorization"))
		if rawToken == "" {
			shared.ErrorResponse(c, shared.ErrMissingAuthToken)
			c.Abort()
			return
		}

		claims, err := VerifyAccessToken(rawToken, accessSecret)
		if err != nil {
			shared.ErrorResponse(c, err)
			c.Abort()
			return
		}

		if blacklistChecker != nil {
			revoked, err := blacklistChecker.IsAccessTokenBlacklisted(c.Request.Context(), claims.ID)
			if err != nil {
				shared.ErrorResponse(c, err)
				c.Abort()
				return
			}
			if revoked {
				shared.ErrorResponse(c, shared.ErrRevokedAccessToken)
				c.Abort()
				return
			}
		}

		c.Set(ContextUserIDKey, claims.Subject)
		c.Set(ContextUserRoleKey, strings.ToUpper(strings.TrimSpace(claims.Role)))
		c.Set(ContextTokenJTIKey, claims.ID)
		c.Set(ContextTokenExpKey, claims.ExpiresAt.Time)
		c.Next()
	}
}

func GetUserIDFromContext(c *gin.Context) string {
	val, exists := c.Get(ContextUserIDKey)
	if !exists {
		return ""
	}
	userID, _ := val.(string)
	return userID
}

func GetUserRoleFromContext(c *gin.Context) string {
	val, exists := c.Get(ContextUserRoleKey)
	if !exists {
		return ""
	}
	role, _ := val.(string)
	return role
}

func GetTokenInfoFromContext(c *gin.Context) (string, time.Time) {
	jti, _ := c.Get(ContextTokenJTIKey)
	exp, _ := c.Get(ContextTokenExpKey)
	jtiStr, _ := jti.(string)
	expTime, _ := exp.(time.Time)
	return jtiStr, expTime
}
