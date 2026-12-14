package ctxdata

import "github.com/gin-gonic/gin"

// KeyRequestID 同时作为 gin.Context 的键和日志字段名。
const KeyRequestID = "request_id"

// KeyUserID 是 gin.Context 中存放当前登录用户 ID 的键。
const KeyUserID = "user_id"

// RequestID 从上下文取请求 ID，缺失时返回空串。
func RequestID(c *gin.Context) string {
	if c == nil {
		return ""
	}
	return c.GetString(KeyRequestID)
}

// SetUserID 写入当前登录用户 ID，由鉴权中间件调用。
func SetUserID(c *gin.Context, id uint64) {
	c.Set(KeyUserID, id)
}

// UserID 读取当前登录用户 ID。
func UserID(c *gin.Context) (uint64, bool) {
	if c == nil {
		return 0, false
	}
	v, ok := c.Get(KeyUserID)
	if !ok {
		return 0, false
	}
	id, ok := v.(uint64)
	return id, ok
}
