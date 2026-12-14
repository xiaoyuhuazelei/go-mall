package dto

import (
	"time"

	"mall/internal/model"
)

// CreateCategoryReq 创建分类。
type CreateCategoryReq struct {
	ParentID uint64 `json:"parent_id"`
	Name     string `json:"name" binding:"required,max=32"`
	Sort     int    `json:"sort"`
}

// UpdateCategoryReq 更新分类，指针字段区分「未传」与「传零值」。
type UpdateCategoryReq struct {
	Name   *string `json:"name" binding:"omitempty,max=32"`
	Sort   *int    `json:"sort"`
	Status *int8   `json:"status" binding:"omitempty,oneof=0 1"`
}

// CategoryResp 分类响应。
type CategoryResp struct {
	ID        uint64    `json:"id"`
	ParentID  uint64    `json:"parent_id"`
	Name      string    `json:"name"`
	Sort      int       `json:"sort"`
	Status    int8      `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

func NewCategoryResp(category *model.Category) CategoryResp {
	if category == nil {
		return CategoryResp{}
	}
	return CategoryResp{
		ID:        category.ID,
		ParentID:  category.ParentID,
		Name:      category.Name,
		Sort:      category.Sort,
		Status:    category.Status,
		CreatedAt: category.CreatedAt,
	}
}

func NewCategoryRespList(list []model.Category) []CategoryResp {
	out := make([]CategoryResp, 0, len(list))
	for i := range list {
		out = append(out, NewCategoryResp(&list[i]))
	}
	return out
}
