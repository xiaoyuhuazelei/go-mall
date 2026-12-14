package model

import "time"

// 订单状态。
const (
	OrderStatusPending  int8 = 0 // 待支付
	OrderStatusPaid     int8 = 1 // 已支付
	OrderStatusCanceled int8 = 2 // 已取消
)

// OrderStatusText 返回状态文案。
func OrderStatusText(status int8) string {
	switch status {
	case OrderStatusPending:
		return "待支付"
	case OrderStatusPaid:
		return "已支付"
	case OrderStatusCanceled:
		return "已取消"
	default:
		return "未知状态"
	}
}

// Order 订单主表。
type Order struct {
	ID              uint64     `gorm:"column:id;primaryKey;autoIncrement"`
	OrderNo         string     `gorm:"column:order_no;type:varchar(32);not null;uniqueIndex:uk_order_no"`
	UserID          uint64     `gorm:"column:user_id;not null"`
	TotalAmount     int64      `gorm:"column:total_amount;not null;default:0"`
	Status          int8       `gorm:"column:status;not null;default:0"`
	ReceiverName    string     `gorm:"column:receiver_name;type:varchar(32);not null"`
	ReceiverPhone   string     `gorm:"column:receiver_phone;type:varchar(20);not null"`
	ReceiverAddress string     `gorm:"column:receiver_address;type:varchar(200);not null"`
	Remark          string     `gorm:"column:remark;type:varchar(200);not null;default:''"`
	PaidAt          *time.Time `gorm:"column:paid_at"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`

	Items []OrderItem `gorm:"foreignKey:OrderID;references:ID"`
}

func (Order) TableName() string {
	return "orders"
}
