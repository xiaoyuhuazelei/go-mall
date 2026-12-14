package middleware

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"mall/pkg/ctxdata"
	"mall/pkg/errs"
	"mall/pkg/logger"
	"mall/pkg/response"
)

// Recovery 捕获 panic，记录堆栈并返回统一错误体，避免进程退出。
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				logger.L().Error("panic recovered",
					zap.Any("panic", r),
					zap.String("request_id", ctxdata.RequestID(c)),
					zap.String("path", c.Request.URL.Path),
					zap.Stack("stack"),
				)
				response.Fail(c, errs.Wrap(fmt.Errorf("panic: %v", r), errs.CodeInternal, "服务器内部错误"))
			}
		}()
		c.Next()
	}
}
