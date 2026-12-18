package dto

import (
	"time"

	"mall/internal/model"
	"mall/pkg/utils"
)

// AddCartItemReq 加购。
// sku_id 优先；不传时兼容旧客户端，按 product_id 解析默认/首个启用 SKU。
type AddCartItemReq struct {
	ProductID *uint64 `json:"product_id" binding:"omitempty,gt=0"`
	SKUID     *uint64 `json:"sku_id" binding:"omitempty,gt=0"`
	Quantity  int     `json:"quantity" binding:"required,gt=0,lte=99"`
}

// UpdateCartItemReq 修改数量。
type UpdateCartItemReq struct {
	Quantity int `json:"quantity" binding:"required,gt=0,lte=99"`
}

// CartItemResp 购物车项，价格与库存实时取自 SKU；商品状态继续用于判断整品上下架。
type CartItemResp struct {
	ID          uint64    `json:"id"`
	ProductID   uint64    `json:"product_id"`
	SKUID       uint64    `json:"sku_id"`
	SKUCode     string    `json:"sku_code"`
	SKUSpec     string    `json:"sku_spec"`
	ProductName string    `json:"product_name"`
	Price       string    `json:"price"`
	Quantity    int       `json:"quantity"`
	Amount      string    `json:"amount"`
	Stock       int       `json:"stock"`
	Status      int8      `json:"status"`
	SKUStatus   int8      `json:"sku_status"`
	Available   bool      `json:"available"`
	CreatedAt   time.Time `json:"created_at"`
}

func NewCartItemResp(item *model.CartItem) CartItemResp {
	if item == nil {
		return CartItemResp{}
	}
	resp := CartItemResp{
		ID:        item.ID,
		ProductID: item.ProductID,
		SKUID:     item.SKUID,
		Quantity:  item.Quantity,
		CreatedAt: item.CreatedAt,
	}
	if item.Product != nil {
		resp.ProductName = item.Product.Name
		resp.Status = item.Product.Status
	}
	if item.SKU != nil {
		resp.SKUCode = item.SKU.SKUCode
		resp.SKUSpec = item.SKU.Spec
		resp.Price = utils.FormatPrice(item.SKU.Price)
		resp.Amount = utils.FormatPrice(item.SKU.Price * int64(item.Quantity))
		resp.Stock = item.SKU.Stock
		resp.SKUStatus = item.SKU.Status
		resp.Available = item.Product != nil &&
			item.Product.Status == model.ProductStatusOnShelf &&
			item.SKU.Status == model.SKUStatusEnabled &&
			item.SKU.Stock >= item.Quantity
	}
	return resp
}

func NewCartItemRespList(list []model.CartItem) []CartItemResp {
	out := make([]CartItemResp, 0, len(list))
	for i := range list {
		out = append(out, NewCartItemResp(&list[i]))
	}
	return out
}
