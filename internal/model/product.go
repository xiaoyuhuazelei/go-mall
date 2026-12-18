package model

import (
	"time"

	"gorm.io/gorm"
)

// 商品状态。
const (
	ProductStatusOffShelf int8 = 0
	ProductStatusOnShelf  int8 = 1
)

// Product 商品，Price 单位为「分」，避免浮点精度问题。
type Product struct {
	ID          uint64         `gorm:"column:id;primaryKey;autoIncrement"`
	CategoryID  uint64         `gorm:"column:category_id;not null"`
	Name        string         `gorm:"column:name;type:varchar(64);not null"`
	Description string         `gorm:"column:description;type:varchar(500);not null;default:''"`
	Price       int64          `gorm:"column:price;not null;default:0"`
	Stock       int            `gorm:"column:stock;not null;default:0"`
	LockedStock int            `gorm:"column:locked_stock;not null;default:0"` // 待支付订单占用
	Sales       int            `gorm:"column:sales;not null;default:0"`
	CoverURL    string         `gorm:"column:cover_url;type:varchar(255);not null;default:''"`
	Status      int8           `gorm:"column:status;not null;default:0"`
	CreatedAt   time.Time      `gorm:"column:created_at"`
	UpdatedAt   time.Time      `gorm:"column:updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"column:deleted_at;index:idx_deleted_at"`

	// 分类是弱关联，仅在 Preload 时填充
	Category *Category `gorm:"foreignKey:CategoryID;references:ID"`

	// SKU 按 id 升序在 Preload 时填充；库存与价格以 SKU 为权威
	SKUs []ProductSKU `gorm:"foreignKey:ProductID;references:ID"`
}

func (Product) TableName() string {
	return "products"
}
