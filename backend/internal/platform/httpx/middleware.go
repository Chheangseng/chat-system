package httpx

import (
	"strings"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/Chheangseng/chat-system/backend/internal/platform/auth"
	"github.com/Chheangseng/chat-system/backend/internal/platform/model"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	contextUserIDKey   = "auth_user_id"
	contextUsernameKey = "auth_username"
)

func AuthMiddleware(jwtManager *auth.JWTManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := extractBearerToken(c.GetHeader("Authorization"))
		if token == "" {
			_ = c.Error(apperr.Unauthorized("MISSING_TOKEN", "missing authorization token", nil))
			c.Abort()
			return
		}

		claims, err := jwtManager.Verify(token)
		if err != nil {
			_ = c.Error(apperr.Unauthorized("INVALID_TOKEN", "invalid or expired token", err))
			c.Abort()
			return
		}

		c.Set(contextUserIDKey, claims.UserID)
		c.Set(contextUsernameKey, claims.Username)
		c.Request = c.Request.WithContext(model.WithActorID(c.Request.Context(), claims.UserID))
		c.Next()
	}
}

func CurrentUserID(c *gin.Context) (uuid.UUID, bool) {
	v, ok := c.Get(contextUserIDKey)
	if !ok {
		return uuid.Nil, false
	}
	id, ok := v.(uuid.UUID)
	return id, ok
}

func ExtractTokenFromRequest(c *gin.Context) string {
	if token := extractBearerToken(c.GetHeader("Authorization")); token != "" {
		return token
	}
	return strings.TrimSpace(c.Query("token"))
}

func extractBearerToken(header string) string {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}
