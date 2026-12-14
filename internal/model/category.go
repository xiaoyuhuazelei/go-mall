package model

import (
	"time"

	"gorm.io/gorm"
)

// 分类状态。
const (
	CategoryStatusDisabled int8 = 0
	CategoryStatusEnabled  int8 = 1
)

// Category 商品分类，parent_id = 0 表示顶级。
type Category struct {
	ID        uint64         `gorm:"column:id;primaryKey;autoIncrement"`
	ParentID  uint64         `gorm:"column:parent_id;not null;default:0"`
	Name      string         `gorm:"column:name;type:varchar(32);not null"`
	Sort      int            `gorm:"column:sort;not null;default:0"`
	Status    int8           `gorm:"column:status;not null;default:1"`
	CreatedAt time.Time      `gorm:"column:created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index:idx_deleted_at"`
}

func (Category) TableName() string {
	return "categories"
}
