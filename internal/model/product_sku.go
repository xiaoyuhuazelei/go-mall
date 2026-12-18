package model

import "time"

// SKU 状态。
const (
	SKUStatusDisabled int8 = 0
	SKUStatusEnabled  int8 = 1
)

// ProductSKU 商品规格。价格单位为「分」，库存与销量按 SKU 独立维护。
//
// SKU 不做软删除：停用后保留历史订单和后台编辑所需的行；商品删除由 products.deleted_at 控制。
type ProductSKU struct {
	ID          uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	ProductID   uint64    `gorm:"column:product_id;not null;uniqueIndex:uk_product_sku_code,priority:1;uniqueIndex:uk_product_sku_spec,priority:1"`
	SKUCode     string    `gorm:"column:sku_code;type:varchar(64);not null;uniqueIndex:uk_product_sku_code,priority:2"`
	Spec        string    `gorm:"column:spec;type:varchar(100);not null;uniqueIndex:uk_product_sku_spec,priority:2"`
	Price       int64     `gorm:"column:price;not null;default:0"`
	Stock       int       `gorm:"column:stock;not null;default:0"`
	LockedStock int       `gorm:"column:locked_stock;not null;default:0"`
	Sales       int       `gorm:"column:sales;not null;default:0"`
	Status      int8      `gorm:"column:status;not null"`
	IsDefault   bool      `gorm:"column:is_default;not null;default:false"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (ProductSKU) TableName() string {
	return "product_skus"
}
