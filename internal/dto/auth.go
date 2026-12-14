package dto

import "time"

// LoginReq 登录入参。
type LoginReq struct {
	Username string `json:"username" binding:"required,min=3,max=32"`
	Password string `json:"password" binding:"required,min=6,max=32"`
}

// LoginResp 登录响应，token 只返回给客户端，服务端不落库。
type LoginResp struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	User      UserResp  `json:"user"`
}
