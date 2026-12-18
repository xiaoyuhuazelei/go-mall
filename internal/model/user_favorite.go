package model

import "time"

// UserFavorite 用户商品收藏。唯一键 (user_id, product_id) 防止重复收藏；
// 取消收藏直接删除记录，收藏列表读取商品当前信息而不是下单快照。
type UserFavorite struct {
	ID        uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	UserID    uint64    `gorm:"column:user_id;not null"`
	ProductID uint64    `gorm:"column:product_id;not null"`
	CreatedAt time.Time `gorm:"column:created_at"`

	// 商品是弱关联，仅在 Preload 时填充；商品名称/价格等不随收藏保存快照。
	Product *Product `gorm:"foreignKey:ProductID;references:ID"`
}

func (UserFavorite) TableName() string {
	return "user_favorites"
}
