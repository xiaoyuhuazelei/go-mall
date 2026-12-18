package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"mall/pkg/ctxdata"
	"mall/pkg/errs"
	"mall/pkg/logger"
	"mall/pkg/response"
	"mall/pkg/utils"
)

// Auth 校验 Authorization: Bearer <token>，通过后把 user_id 写入 ctx。
// 只校验 token 本身，不查库；账号状态由 RequireActiveUser / RequireAdmin 二次校验。
func Auth(tokens *utils.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := strings.TrimSpace(c.GetHeader("Authorization"))
		if header == "" {
			response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
			return
		}

		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			response.Fail(c, errs.New(errs.CodeUnauthorized, "Authorization 格式应为 Bearer <token>"))
			return
		}

		claims, err := tokens.Parse(strings.TrimSpace(parts[1]))
		if err != nil {
			logger.L().Warn("token 校验失败",
				zap.String("request_id", ctxdata.RequestID(c)),
				zap.Error(err),
			)
			response.Fail(c, errs.Wrap(err, errs.CodeTokenInvalid, ""))
			return
		}

		ctxdata.SetUserID(c, claims.UserID)
		c.Next()
	}
}
