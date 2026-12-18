package dto

import (
	"time"

	"mall/internal/model"
)

// PageReq 通用分页入参。
type PageReq struct {
	Page int `form:"page"`
	Size int `form:"size"`
}

const (
	defaultPage = 1
	defaultSize = 10
	maxSize     = 100
)

// Normalize 兜底分页参数，避免 size 过大拖垮数据库。
func (p *PageReq) Normalize() {
	if p.Page <= 0 {
		p.Page = defaultPage
	}
	if p.Size <= 0 {
		p.Size = defaultSize
	}
	if p.Size > maxSize {
		p.Size = maxSize
	}
}

// Offset 计算 SQL 偏移量。
func (p *PageReq) Offset() int {
	return (p.Page - 1) * p.Size
}

// CreateUserReq 创建用户入参。
type CreateUserReq struct {
	Username string `json:"username" binding:"required,min=3,max=32,alphanum"`
	Password string `json:"password" binding:"required,min=6,max=32"`
	Nickname string `json:"nickname" binding:"max=32"`
	Email    string `json:"email" binding:"omitempty,email,max=64"`
}

// UserListReq 管理端用户列表查询条件。
type UserListReq struct {
	Page    int    `form:"page"`
	Size    int    `form:"size"`
	Keyword string `form:"keyword" binding:"max=32"`
	Status  *int8  `form:"status" binding:"omitempty,oneof=0 1"`
	Role    *int8  `form:"role" binding:"omitempty,oneof=0 1"`
}

// UpdateUserStatusReq 启用 / 禁用用户。
// 使用指针区分「字段没传」与「显式传 0」：0 是合法状态，不能用 required 直接校验 int。
type UpdateUserStatusReq struct {
	Status *int8 `json:"status" binding:"required,oneof=0 1"`
}

// UpdateUserRoleReq 授予 / 撤销管理员角色。
type UpdateUserRoleReq struct {
	Role *int8 `json:"role" binding:"required,oneof=0 1"`
}

// GetUserReq 路径参数。
type GetUserReq struct {
	ID uint64 `uri:"id" binding:"required,gt=0"`
}

// UserResp 对外用户信息，绝不包含密码。
type UserResp struct {
	ID        uint64    `json:"id"`
	Username  string    `json:"username"`
	Nickname  string    `json:"nickname"`
	Email     string    `json:"email,omitempty"`
	Status    int8      `json:"status"`
	Role      int8      `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// NewUserResp 实体转响应体，屏蔽 password 字段。
func NewUserResp(u *model.User) UserResp {
	if u == nil {
		return UserResp{}
	}
	email := ""
	if u.Email != nil {
		email = *u.Email
	}
	return UserResp{
		ID:        u.ID,
		Username:  u.Username,
		Nickname:  u.Nickname,
		Email:     email,
		Status:    u.Status,
		Role:      u.Role,
		CreatedAt: u.CreatedAt,
	}
}

// NewUserRespList 批量转换。
func NewUserRespList(list []model.User) []UserResp {
	out := make([]UserResp, 0, len(list))
	for i := range list {
		out = append(out, NewUserResp(&list[i]))
	}
	return out
}
