package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"mall/pkg/ctxdata"
	"mall/pkg/errs"
	"mall/pkg/logger"
)

// Body 是全局统一的响应结构。
type Body struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// PageData 统一分页返回。
type PageData[T any] struct {
	List  []T   `json:"list"`
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Size  int   `json:"size"`
}

// OK 返回成功响应。
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Body{
		Code:      int(errs.CodeOK),
		Message:   "ok",
		Data:      data,
		RequestID: ctxdata.RequestID(c),
	})
}

// Page 返回分页数据。
func Page[T any](c *gin.Context, list []T, total int64, page, size int) {
	if list == nil {
		list = []T{}
	}
	OK(c, PageData[T]{List: list, Total: total, Page: page, Size: size})
}

// Fail 统一错误出口：非 BizError 一律按内部错误处理并记录原因。
func Fail(c *gin.Context, err error) {
	be, ok := errs.As(err)
	if !ok {
		be = errs.Wrap(err, errs.CodeInternal, "")
	}
	if be.Err != nil {
		logger.L().Error("request failed",
			zap.Int("code", int(be.Code)),
			zap.String("path", c.Request.URL.Path),
			zap.String("request_id", ctxdata.RequestID(c)),
			zap.Error(be.Err),
		)
	}
	c.AbortWithStatusJSON(errs.HTTPStatus(be.Code), Body{
		Code:      int(be.Code),
		Message:   be.Message,
		RequestID: ctxdata.RequestID(c),
	})
}
