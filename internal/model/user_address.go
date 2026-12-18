package model

import "time"

// UserAddress 用户收货地址。下单时快照到 orders.receiver_*，删除地址不影响历史订单。
type UserAddress struct {
	ID            uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	UserID        uint64 `gorm:"column:user_id;not null;index:idx_user_id"`
	ReceiverName  string `gorm:"column:receiver_name;type:varchar(32);not null"`
	ReceiverPhone string `gorm:"column:receiver_phone;type:varchar(20);not null"`
	Province      string `gorm:"column:province;type:varchar(32);not null;default:''"`
	City          string `gorm:"column:city;type:varchar(32);not null;default:''"`
	District      string `gorm:"column:district;type:varchar(32);not null;default:''"`
	Detail        string `gorm:"column:detail;type:varchar(200);not null"`
	IsDefault     bool   `gorm:"column:is_default;not null;default:false"`
	// DefaultUserID 是数据库生成列：默认地址取 user_id，非默认取 NULL，用于唯一约束。
	// -> 表示只读，GORM 写入时不会覆盖数据库计算。
	DefaultUserID *uint64   `gorm:"column:default_user_id;->"`
	CreatedAt     time.Time `gorm:"column:created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at"`
}

func (UserAddress) TableName() string {
	return "user_addresses"
}

// FullAddress 省市区 + 详细地址拼成订单快照用的单行地址。
func (a *UserAddress) FullAddress() string {
	if a == nil {
		return ""
	}
	return a.Province + a.City + a.District + a.Detail
}
