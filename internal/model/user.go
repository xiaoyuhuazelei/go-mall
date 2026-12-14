package model

import (
	"time"

	"gorm.io/gorm"
)

// 用户状态。
const (
	UserStatusDisabled int8 = 0
	UserStatusActive   int8 = 1
)

// User 用户表实体，只描述数据结构，不含业务逻辑。
type User struct {
	ID        uint64         `gorm:"column:id;primaryKey;autoIncrement"`
	Username  string         `gorm:"column:username;type:varchar(32);not null;uniqueIndex:uk_username"`
	Password  string         `gorm:"column:password;type:varchar(100);not null"`
	Nickname  string         `gorm:"column:nickname;type:varchar(32);not null;default:''"`
	Email     *string        `gorm:"column:email;type:varchar(64);uniqueIndex:uk_email"`
	Status    int8           `gorm:"column:status;not null;default:1"`
	CreatedAt time.Time      `gorm:"column:created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index:idx_deleted_at"`
}

func (User) TableName() string {
	return "users"
}
