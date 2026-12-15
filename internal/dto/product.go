package dto

import (
	"time"

	"mall/internal/model"
	"mall/pkg/utils"
)

// CreateProductReq 创建商品。
type CreateProductReq struct {
	CategoryID  uint64 `json:"category_id" binding:"required,gt=0"`
	Name        string `json:"name" binding:"required,max=64"`
	Description string `json:"description" binding:"max=500"`
	Price       string `json:"price" binding:"required"` // 元，如 "19.90"
	Stock       int    `json:"stock" binding:"gte=0"`
	CoverURL    string `json:"cover_url" binding:"max=255"`
}

// UpdateProductReq 更新商品，指针字段区分「未传」与「传零值」。
type UpdateProductReq struct {
	CategoryID  *uint64 `json:"category_id" binding:"omitempty,gt=0"`
	Name        *string `json:"name" binding:"omitempty,max=64"`
	Description *string `json:"description" binding:"omitempty,max=500"`
	Price       *string `json:"price"`
	Stock       *int    `json:"stock" binding:"omitempty,gte=0"`
	CoverURL    *string `json:"cover_url" binding:"omitempty,max=255"`
}

// UpdateProductStatusReq 上下架入参。
type UpdateProductStatusReq struct {
	Status int8 `json:"status" binding:"oneof=0 1"`
}

// ProductListReq 列表查询参数。
type ProductListReq struct {
	Page       int    `form:"page"`
	Size       int    `form:"size"`
	Keyword    string `form:"keyword" binding:"max=32"`
	CategoryID uint64 `form:"category_id"`
	MinPrice   string `form:"min_price"` // 元
	MaxPrice   string `form:"max_price"` // 元
	Sort       string `form:"sort"`      // created_at / price / sales
	Order      string `form:"order"`     // asc / desc
}

// AdminProductListReq 管理端商品列表，与公开列表不同：可以按上下架状态筛选。
type AdminProductListReq struct {
	Page       int    `form:"page"`
	Size       int    `form:"size"`
	Keyword    string `form:"keyword" binding:"max=32"`
	CategoryID uint64 `form:"category_id"`
	MinPrice   string `form:"min_price"`
	MaxPrice   string `form:"max_price"`
	Status     *int8  `form:"status" binding:"omitempty,oneof=0 1"`
	Sort       string `form:"sort"`
	Order      string `form:"order"`
}

// ProductResp 商品响应，price 用「元」字符串返回。
type ProductResp struct {
	ID           uint64    `json:"id"`
	CategoryID   uint64    `json:"category_id"`
	CategoryName string    `json:"category_name,omitempty"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Price        string    `json:"price"`
	Stock        int       `json:"stock"`
	Sales        int       `json:"sales"`
	CoverURL     string    `json:"cover_url"`
	Status       int8      `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

func NewProductResp(product *model.Product) ProductResp {
	if product == nil {
		return ProductResp{}
	}
	categoryName := ""
	if product.Category != nil {
		categoryName = product.Category.Name
	}
	return ProductResp{
		ID:           product.ID,
		CategoryID:   product.CategoryID,
		CategoryName: categoryName,
		Name:         product.Name,
		Description:  product.Description,
		Price:        utils.FormatPrice(product.Price),
		Stock:        product.Stock,
		Sales:        product.Sales,
		CoverURL:     product.CoverURL,
		Status:       product.Status,
		CreatedAt:    product.CreatedAt,
	}
}

func NewProductRespList(list []model.Product) []ProductResp {
	out := make([]ProductResp, 0, len(list))
	for i := range list {
		out = append(out, NewProductResp(&list[i]))
	}
	return out
}
