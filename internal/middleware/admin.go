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

// RequireAdmin 必须放在 Auth 之后：它按 user_id 查库确认角色。
//
// 为什么不把角色放进 JWT：管理员被降权后，旧 token 在过期前仍然有效；
// 管理员接口调用频率低，一次主键查询换取「改角色立即生效」是划算的。
func RequireAdmin(users repository.UserRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := ctxdata.UserID(c)
		if !ok {
			response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
			return
		}

		user, err := users.GetByID(c.Request.Context(), userID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
				return
			}
			logger.L().Error("查询管理员信息失败",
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
		if !user.IsAdmin() {
			response.Fail(c, errs.New(errs.CodeForbidden, "需要管理员权限"))
			return
		}
		c.Next()
	}
}
