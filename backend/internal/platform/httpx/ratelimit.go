package httpx

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/Chheangseng/chat-system/backend/internal/platform/redisx"
	"github.com/gin-gonic/gin"
)

// RateLimitMiddleware enforces a fixed/sliding window rate limit backed by Redis.
// On Redis failure it fails open so a cache blip does not take down the API.
func RateLimitMiddleware(limiter *redisx.RateLimiter, scope string, limit int64, window time.Duration, keyFn func(*gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if limiter == nil || limit <= 0 || window <= 0 {
			c.Next()
			return
		}

		id := keyFn(c)
		if id == "" {
			id = c.ClientIP()
		}
		res, err := limiter.Allow(c.Request.Context(), scope+":"+id, limit, window)
		if err != nil {
			c.Next()
			return
		}

		c.Writer.Header().Set("X-RateLimit-Remaining", strconv.FormatInt(res.Remaining, 10))
		if !res.Allowed {
			retrySecs := int(math.Ceil(res.RetryAfter.Seconds()))
			if retrySecs < 1 {
				retrySecs = 1
			}
			c.Writer.Header().Set("Retry-After", strconv.Itoa(retrySecs))
			_ = c.Error(apperr.TooManyRequests("RATE_LIMITED", fmt.Sprintf("rate limit exceeded; retry in %ds", retrySecs), nil))
			c.Abort()
			return
		}
		c.Next()
	}
}
