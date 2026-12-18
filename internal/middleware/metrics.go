package middleware

import (
	"time"

	"github.com/gin-gonic/gin"

	"mall/pkg/metrics"
)

// Metrics 采集 HTTP 指标：请求数、耗时分布、并发数。
//
// route 取 c.FullPath()（路由模板，如 /api/v1/orders/:id），而不是原始 path，
// 否则订单 id 会把时间序列基数打爆。
func Metrics(m *metrics.Metrics) gin.HandlerFunc {
	if m == nil {
		return func(c *gin.Context) { c.Next() }
	}

	return func(c *gin.Context) {
		start := time.Now()
		m.IncInFlight()
		defer m.DecInFlight()
		c.Next()

		route := c.FullPath()
		if route == "" {
			// 404 等未匹配路由统一归到一个标签，避免每个乱敲的 URL 都成一个序列
			route = "unmatched"
		}
		status := c.Writer.Status()
		if status == 0 {
			status = 200
		}
		m.ObserveHTTP(c.Request.Method, route, status, time.Since(start).Seconds())
	}
}
