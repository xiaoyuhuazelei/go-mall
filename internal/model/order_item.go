package model

import "time"

// OrderItem 订单明细，保存下单时的商品快照。
// 商品后续改名、调价、下架都不影响历史订单。
type OrderItem struct {
	ID          uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	OrderID     uint64    `gorm:"column:order_id;not null"`
	ProductID   uint64    `gorm:"column:product_id;not null"`
	SKUID       uint64    `gorm:"column:sku_id;not null"`
	SKUCode     string    `gorm:"column:sku_code;type:varchar(64);not null;default:''"`
	SKUSpec     string    `gorm:"column:sku_spec;type:varchar(100);not null;default:''"`
	ProductName string    `gorm:"column:product_name;type:varchar(64);not null"`
	Price       int64     `gorm:"column:price;not null"`
	Quantity    int       `gorm:"column:quantity;not null"`
	Amount      int64     `gorm:"column:amount;not null"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (OrderItem) TableName() string {
	return "order_items"
}
