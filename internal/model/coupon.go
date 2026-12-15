package model

import "time"

// 优惠券模板状态。
const (
	CouponStatusDisabled int8 = 0 // 已停发
	CouponStatusEnabled  int8 = 1 // 发放中
)

// 用户优惠券状态。
const (
	UserCouponStatusUnused int8 = 0 // 未使用
	UserCouponStatusUsed   int8 = 1 // 已使用（占用中/已支付）
)

// Coupon 优惠券模板。status 只控制是否还能领取；已领取的券在有效期内仍可使用。
// 金额字段单位为分。
type Coupon struct {
	ID             uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	Title          string    `gorm:"column:title;type:varchar(64);not null"`
	Amount         int64     `gorm:"column:amount;not null"`
	MinOrderAmount int64     `gorm:"column:min_order_amount;not null"`
	TotalStock     int       `gorm:"column:total_stock;not null"`
	IssuedCount    int       `gorm:"column:issued_count;not null"`
	StartAt        time.Time `gorm:"column:start_at;not null"`
	EndAt          time.Time `gorm:"column:end_at;not null"`
	Status         int8      `gorm:"column:status;not null;default:1"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
}

func (Coupon) TableName() string {
	return "coupons"
}

// UserCoupon 用户领取的优惠券。状态 0 未使用、1 已使用；order_id 记录当前占用的订单。
type UserCoupon struct {
	ID        uint64     `gorm:"column:id;primaryKey;autoIncrement"`
	UserID    uint64     `gorm:"column:user_id;not null"`
	CouponID  uint64     `gorm:"column:coupon_id;not null"`
	Status    int8       `gorm:"column:status;not null;default:0"`
	OrderID   *uint64    `gorm:"column:order_id"`
	ClaimedAt time.Time  `gorm:"column:claimed_at"`
	UsedAt    *time.Time `gorm:"column:used_at"`
	Coupon    *Coupon    `gorm:"foreignKey:CouponID;references:ID"`
}

func (UserCoupon) TableName() string {
	return "user_coupons"
}
