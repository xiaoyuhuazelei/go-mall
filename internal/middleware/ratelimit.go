package middleware

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"mall/pkg/errs"
	"mall/pkg/logger"
	"mall/pkg/metrics"
	"mall/pkg/ratelimit"
	"mall/pkg/response"
)

// RateLimitOptions 限流中间件配置。
type RateLimitOptions struct {
	Limiter *ratelimit.Limiter
	Rule    ratelimit.Rule
	Scope   string // 指标标签，如 login / order
	Key     func(*gin.Context) string
	Metrics *metrics.Metrics
}

// RateLimit 令牌桶限流。
//
// 语义：
//   - 超限：429 + Retry-After，请求不再进入 controller；
//   - Redis 不可用：fail-open，WARN 后放行（限流失效好过拒绝正常用户）。
func RateLimit(opts RateLimitOptions) gin.HandlerFunc {
	if opts.Limiter == nil || !opts.Rule.Enabled() {
		return func(c *gin.Context) { c.Next() }
	}

	return func(c *gin.Context) {
		allowed, remaining, err := opts.Limiter.Allow(c.Request.Context(), opts.Key(c), opts.Rule)
		if err != nil {
			logger.L().Warn("限流器不可用，放行请求",
				zap.String("scope", opts.Scope), zap.Error(err))
			c.Next()
			return
		}

		c.Header("X-RateLimit-Remaining", strconv.Itoa(remaining))
		if !allowed {
			opts.Metrics.RateLimited(opts.Scope)
			c.Header("Retry-After", "1")
			response.Fail(c, errs.New(errs.CodeTooManyRequests, ""))
			c.Abort()
			return
		}

		c.Next()
	}
}
