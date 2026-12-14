package model

import "time"

// CartItem 购物车项，user_id + product_id 唯一。
type CartItem struct {
	ID        uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	UserID    uint64    `gorm:"column:user_id;not null;uniqueIndex:uk_user_product"`
	ProductID uint64    `gorm:"column:product_id;not null;uniqueIndex:uk_user_product"`
	Quantity  int       `gorm:"column:quantity;not null;default:1"`
	CreatedAt time.Time `gorm:"column:created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at"`

	// 商品信息实时查询，仅在 Preload 时填充
	Product *Product `gorm:"foreignKey:ProductID;references:ID"`
}

func (CartItem) TableName() string {
	return "cart_items"
}
