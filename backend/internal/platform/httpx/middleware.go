package httpx

import (
	"net/http"
	"strings"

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
		token := ExtractBearerToken(c.GetHeader("Authorization"))
		if token == "" {
			_ = c.Error(auth.MissingToken())
			c.Abort()
			return
		}

		claims, err := jwtManager.Verify(token)
		if err != nil {
			_ = c.Error(auth.InvalidToken(err))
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

func CurrentUsername(c *gin.Context) string {
	v, ok := c.Get(contextUsernameKey)
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return s
}

func ExtractBearerToken(header string) string {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

// MaxBodySizeMiddleware caps JSON/request body sizes to protect memory and parser CPU.
func MaxBodySizeMiddleware(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}

// IsOriginAllowed checks an Origin header against the configured allowlist.
// An empty Origin header (non-browser clients / same-origin CLI) is allowed when allowEmpty is true.
func IsOriginAllowed(origin string, allowed []string, allowEmpty bool) bool {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if origin == "" {
		return allowEmpty
	}
	for _, entry := range allowed {
		norm := strings.TrimRight(strings.TrimSpace(entry), "/")
		if norm == "*" || strings.EqualFold(norm, origin) {
			return true
		}
	}
	return false
}

// CORSMiddleware enforces the configured Origin allowlist and answers preflight OPTIONS requests.
func CORSMiddleware(allowedOrigins []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && IsOriginAllowed(origin, allowedOrigins, false) {
			c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
			c.Writer.Header().Set("Vary", "Origin")
			c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			c.Writer.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID, Idempotency-Key")
			c.Writer.Header().Set("Access-Control-Expose-Headers", "X-Request-ID, X-RateLimit-Remaining")
			c.Writer.Header().Set("Access-Control-Max-Age", "600")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
