package interceptor

import (
	"be-terramesh-auth-service/internal/shared"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	RoleSuperAdmin = "SUPERADMIN"
	RoleAdmin      = "ADMIN"
	RoleUser       = "USER"
	RoleGuest      = "GUEST"
)

func RequireRoles(allowedRoles ...string) gin.HandlerFunc {
	allowedSet := make(map[string]struct{}, len(allowedRoles))
	for _, r := range allowedRoles {
		normalized := strings.ToUpper(strings.TrimSpace(r))
		if normalized != "" {
			allowedSet[normalized] = struct{}{}
		}
	}

	return func(c *gin.Context) {
		userRole := strings.ToUpper(strings.TrimSpace(GetUserRoleFromContext(c)))
		if userRole == "" {
			shared.ErrorResponse(c, shared.ErrMissingAuthToken)
			c.Abort()
			return
		}

		if _, allowed := allowedSet[userRole]; !allowed {
			shared.ErrorResponse(c, shared.ErrForbiddenAccess)
			c.Abort()
			return
		}

		c.Next()
	}
}
