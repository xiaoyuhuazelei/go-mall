package model

import "time"

// 订单状态。
const (
	OrderStatusPending   int8 = 0 // 待支付
	OrderStatusPaid      int8 = 1 // 已支付（待发货）
	OrderStatusCanceled  int8 = 2 // 已取消
	OrderStatusShipped   int8 = 3 // 已发货
	OrderStatusCompleted int8 = 4 // 已完成（已收货）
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
	case OrderStatusShipped:
		return "已发货"
	case OrderStatusCompleted:
		return "已完成"
	default:
		return "未知状态"
	}
}

// IsPaidStatus 判断订单是否已支付（含已发货/已完成）。
// 支付回调幂等用：这些状态都代表钱已收到，延迟回调不能再报状态错误。
func IsPaidStatus(status int8) bool {
	return status == OrderStatusPaid || status == OrderStatusShipped || status == OrderStatusCompleted
}

// Order 订单主表。
// OriginalAmount 是优惠前商品小计，DiscountAmount 是优惠金额，TotalAmount 始终是实付金额。
type Order struct {
	ID      uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	OrderNo string `gorm:"column:order_no;type:varchar(32);not null;uniqueIndex:uk_order_no"`
	UserID  uint64 `gorm:"column:user_id;not null;uniqueIndex:uk_user_idem,priority:1"`
	// IdempotencyKey 客户端幂等键：同一用户 + 同一 key 只能有一笔订单。
	// 用指针是为了让「没传」写成 NULL——MySQL 唯一索引允许多个 NULL，
	// 否则空串会互相冲突，老客户端第二单就下不了。
	IdempotencyKey  *string    `gorm:"column:idempotency_key;type:varchar(64);uniqueIndex:uk_user_idem,priority:2"`
	TotalAmount     int64      `gorm:"column:total_amount;not null;default:0"`
	OriginalAmount  int64      `gorm:"column:original_amount;not null;default:0"`
	DiscountAmount  int64      `gorm:"column:discount_amount;not null;default:0"`
	UserCouponID    *uint64    `gorm:"column:user_coupon_id"`
	CouponTitle     string     `gorm:"column:coupon_title;type:varchar(64);not null;default:''"`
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
