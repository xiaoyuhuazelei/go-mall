package dto

import (
	"time"

	"mall/internal/model"
)

// FavoriteReq 收藏商品；product_id 来自请求体而不是客户端可伪造的 user_id。
type FavoriteReq struct {
	ProductID uint64 `json:"product_id" binding:"required,gt=0"`
}

// FavoriteProductReq 收藏接口路径中的商品 ID。
type FavoriteProductReq struct {
	ProductID uint64 `uri:"product_id" binding:"required,gt=0"`
}

// FavoriteStatusResp 收藏状态：新增、取消与状态查询共用同一结构，客户端无需根据接口猜值。
type FavoriteStatusResp struct {
	ProductID uint64 `json:"product_id"`
	Favorited bool   `json:"favorited"`
}

// FavoriteResp 收藏列表项。Product 复用公开商品结构，读取时取当前商品信息。
type FavoriteResp struct {
	ID        uint64      `json:"id"`
	ProductID uint64      `json:"product_id"`
	Product   ProductResp `json:"product"`
	CreatedAt time.Time   `json:"created_at"`
}

func NewFavoriteStatusResp(productID uint64, favorited bool) FavoriteStatusResp {
	return FavoriteStatusResp{ProductID: productID, Favorited: favorited}
}

func NewFavoriteResp(favorite *model.UserFavorite) FavoriteResp {
	if favorite == nil {
		return FavoriteResp{}
	}
	return FavoriteResp{
		ID:        favorite.ID,
		ProductID: favorite.ProductID,
		Product:   NewPublicProductResp(favorite.Product),
		CreatedAt: favorite.CreatedAt,
	}
}

func NewFavoriteRespList(list []model.UserFavorite) []FavoriteResp {
	out := make([]FavoriteResp, 0, len(list))
	for i := range list {
		out = append(out, NewFavoriteResp(&list[i]))
	}
	return out
}
