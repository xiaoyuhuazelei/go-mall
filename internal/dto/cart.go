package dto

import (
	"time"

	"mall/internal/model"
	"mall/pkg/utils"
)

// AddCartItemReq 加购。
type AddCartItemReq struct {
	ProductID uint64 `json:"product_id" binding:"required,gt=0"`
	Quantity  int    `json:"quantity" binding:"required,gt=0,lte=99"`
}

// UpdateCartItemReq 修改数量。
type UpdateCartItemReq struct {
	Quantity int `json:"quantity" binding:"required,gt=0,lte=99"`
}

// CartItemResp 购物车项，价格与库存实时取自商品表。
type CartItemResp struct {
	ID          uint64    `json:"id"`
	ProductID   uint64    `json:"product_id"`
	ProductName string    `json:"product_name"`
	Price       string    `json:"price"`
	Quantity    int       `json:"quantity"`
	Amount      string    `json:"amount"`
	Stock       int       `json:"stock"`
	Status      int8      `json:"status"`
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
		Quantity:  item.Quantity,
		CreatedAt: item.CreatedAt,
	}
	if item.Product != nil {
		resp.ProductName = item.Product.Name
		resp.Price = utils.FormatPrice(item.Product.Price)
		resp.Amount = utils.FormatPrice(item.Product.Price * int64(item.Quantity))
		resp.Stock = item.Product.Stock
		resp.Status = item.Product.Status
		resp.Available = item.Product.Status == model.ProductStatusOnShelf && item.Product.Stock >= item.Quantity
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
