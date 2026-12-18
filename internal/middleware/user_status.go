package middleware

import (
	"errors"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/ctxdata"
	"mall/pkg/errs"
	"mall/pkg/logger"
	"mall/pkg/response"
)

// RequireActiveUser 必须放在 Auth 之后：它按 user_id 查库确认账号仍处于启用状态。
//
// 角色和状态都不放进 JWT，否则管理员禁用账号后旧 token 仍能继续下单/支付。
// 用户侧接口读多写少，这里每次查一次主键，换取禁用即时生效。
func RequireActiveUser(users repository.UserRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := ctxdata.UserID(c)
		if !ok {
			response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
			return
		}

		user, err := users.GetByID(c.Request.Context(), userID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				response.Fail(c, errs.New(errs.CodeTokenInvalid, ""))
				return
			}
			logger.L().Error("查询登录用户状态失败",
				zap.String("request_id", ctxdata.RequestID(c)),
				zap.Uint64("user_id", userID),
				zap.Error(err),
			)
			response.Fail(c, errs.New(errs.CodeInternal, ""))
			return
		}
		if user.Status != model.UserStatusActive {
			response.Fail(c, errs.New(errs.CodeUserDisabled, ""))
			return
		}
		c.Next()
	}
}
