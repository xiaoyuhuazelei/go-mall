package middleware

import (
	"bytes"
	"io"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"mall/pkg/ctxdata"
	"mall/pkg/errs"
	"mall/pkg/logger"
	"mall/pkg/pay"
	"mall/pkg/response"
)

// 回调报文上限：网关回调和验签都需要把报文读进内存，必须有上限。
const maxCallbackBody = 1 << 20 // 1 MiB

// PaySignature 校验支付网关回调签名。
//
// 必须在 Controller 绑定 body 之前执行，所以这里读完 raw body 后要原样放回去：
// 验签必须基于原始字节（重新序列化后的 JSON 不是同一份报文），而业务还要解析它。
func PaySignature(secret string, maxSkew time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, err := io.ReadAll(io.LimitReader(c.Request.Body, maxCallbackBody+1))
		if err != nil {
			response.Fail(c, errs.New(errs.CodeInvalidParam, "读取回调报文失败"))
			return
		}
		if len(raw) > maxCallbackBody {
			response.Fail(c, errs.New(errs.CodeInvalidParam, "回调报文过大"))
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(raw))

		timestamp := c.GetHeader("X-Pay-Timestamp")
		signature := c.GetHeader("X-Pay-Signature")
		if err := pay.Verify(secret, timestamp, signature, raw, maxSkew, time.Now()); err != nil {
			logger.L().Warn("支付回调验签失败",
				zap.String("request_id", ctxdata.RequestID(c)),
				zap.String("ip", c.ClientIP()),
				zap.String("reason", err.Error()),
			)
			response.Fail(c, errs.New(errs.CodePaySignInvalid, ""))
			return
		}
		c.Next()
	}
}
