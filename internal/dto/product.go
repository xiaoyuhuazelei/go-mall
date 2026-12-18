package dto

import (
	"time"

	"mall/internal/model"
	"mall/pkg/utils"
)

// ProductSKUReq 单个 SKU 入参；Create 时不要传 id，Update 时传 id 表示更新已有 SKU。
// status/is_default 用指针区分「未传」与「显式传 false/0」。
type ProductSKUReq struct {
	ID        *uint64 `json:"id"`
	SKUCode   string  `json:"sku_code" binding:"max=64"`
	Spec      string  `json:"spec" binding:"max=100"`
	Price     string  `json:"price"`
	Stock     int     `json:"stock" binding:"gte=0"`
	Status    *int8   `json:"status" binding:"omitempty,oneof=0 1"`
	IsDefault *bool   `json:"is_default"`
}

// CreateProductReq 创建商品。
// skus 为空时兼容旧客户端：用 price/stock 生成一个 DEFAULT 默认 SKU。
type CreateProductReq struct {
	CategoryID  uint64          `json:"category_id" binding:"required,gt=0"`
	Name        string          `json:"name" binding:"required,max=64"`
	Description string          `json:"description" binding:"max=500"`
	Price       string          `json:"price"` // 旧版商品价，元，如 "19.90"
	Stock       int             `json:"stock" binding:"gte=0"`
	SKUs        []ProductSKUReq `json:"skus"`
	CoverURL    string          `json:"cover_url" binding:"max=255"`
}

// UpdateProductReq 更新商品，指针字段区分「未传」与「传零值」。
// skus 非 nil 时按 SKU 列表同步；不传 skus 时旧 price/stock 只允许更新单一启用 SKU。
type UpdateProductReq struct {
	CategoryID  *uint64          `json:"category_id" binding:"omitempty,gt=0"`
	Name        *string          `json:"name" binding:"omitempty,max=64"`
	Description *string          `json:"description" binding:"omitempty,max=500"`
	Price       *string          `json:"price"`
	Stock       *int             `json:"stock" binding:"omitempty,gte=0"`
	SKUs        *[]ProductSKUReq `json:"skus"`
	CoverURL    *string          `json:"cover_url" binding:"omitempty,max=255"`
}

// UpdateProductStatusReq 上下架入参。
// 使用指针区分「字段没传」与「显式传 0（下架）」。
type UpdateProductStatusReq struct {
	Status *int8 `json:"status" binding:"required,oneof=0 1"`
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

// ProductSKUResp SKU 响应，price 用「元」字符串返回。
type ProductSKUResp struct {
	ID        uint64 `json:"id"`
	SKUCode   string `json:"sku_code"`
	Spec      string `json:"spec"`
	Price     string `json:"price"`
	Stock     int    `json:"stock"`
	Sales     int    `json:"sales"`
	Status    int8   `json:"status"`
	IsDefault bool   `json:"is_default"`
}

// ProductResp 商品响应，price 用「元」字符串返回。
type ProductResp struct {
	ID           uint64           `json:"id"`
	CategoryID   uint64           `json:"category_id"`
	CategoryName string           `json:"category_name,omitempty"`
	Name         string           `json:"name"`
	Description  string           `json:"description"`
	Price        string           `json:"price"`
	Stock        int              `json:"stock"`
	Sales        int              `json:"sales"`
	CoverURL     string           `json:"cover_url"`
	Status       int8             `json:"status"`
	SKUs         []ProductSKUResp `json:"skus,omitempty"`
	DefaultSKUID uint64           `json:"default_sku_id,omitempty"`
	CreatedAt    time.Time        `json:"created_at"`
}

func NewProductResp(product *model.Product) ProductResp {
	return newProductResp(product, true)
}

// NewPublicProductResp 公开商品详情：只暴露启用 SKU，避免把后台停用规格带给 C 端。
func NewPublicProductResp(product *model.Product) ProductResp {
	return newProductResp(product, false)
}

func newProductResp(product *model.Product, includeDisabled bool) ProductResp {
	if product == nil {
		return ProductResp{}
	}
	categoryName := ""
	if product.Category != nil {
		categoryName = product.Category.Name
	}

	skus := make([]ProductSKUResp, 0, len(product.SKUs))
	var defaultSKUID uint64
	for i := range product.SKUs {
		sku := &product.SKUs[i]
		if !includeDisabled && sku.Status != model.SKUStatusEnabled {
			continue
		}
		skus = append(skus, ProductSKUResp{
			ID:        sku.ID,
			SKUCode:   sku.SKUCode,
			Spec:      sku.Spec,
			Price:     utils.FormatPrice(sku.Price),
			Stock:     sku.Stock,
			Sales:     sku.Sales,
			Status:    sku.Status,
			IsDefault: sku.IsDefault,
		})
		if defaultSKUID == 0 && sku.IsDefault {
			defaultSKUID = sku.ID
		}
	}
	if defaultSKUID == 0 && len(skus) > 0 {
		for i := range product.SKUs {
			if product.SKUs[i].Status == model.SKUStatusEnabled {
				defaultSKUID = product.SKUs[i].ID
				break
			}
		}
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
		SKUs:         skus,
		DefaultSKUID: defaultSKUID,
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
