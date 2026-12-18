package repository

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"mall/internal/model"
	"mall/pkg/database"
)

// UserFilter 管理端用户列表的查询条件。
type UserFilter struct {
	Keyword string // 用户名 / 昵称 / 邮箱模糊匹配
	Status  *int8
	Role    *int8
	Offset  int
	Limit   int
}

// UserStats 用户概览统计。
type UserStats struct {
	Total  int64
	Active int64
	Admins int64
}

// UserRepository 只定义数据访问能力，实现可替换（GORM / 缓存）。
type UserRepository interface {
	Create(ctx context.Context, user *model.User) error
	GetByID(ctx context.Context, id uint64) (*model.User, error)
	// LockByID 锁定并返回用户行，供购物车/地址簿等按用户串行化的写事务使用。
	LockByID(ctx context.Context, id uint64) (*model.User, error)
	GetByUsername(ctx context.Context, username string) (*model.User, error)
	List(ctx context.Context, filter UserFilter) ([]model.User, int64, error)
	UpdateFields(ctx context.Context, id uint64, fields map[string]any) error
	Stats(ctx context.Context) (UserStats, error)
}

type userRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) UserRepository {
	return &userRepository{db: db}
}

func (r *userRepository) Create(ctx context.Context, user *model.User) error {
	return database.From(ctx, r.db).Create(user).Error
}

func (r *userRepository) GetByID(ctx context.Context, id uint64) (*model.User, error) {
	var user model.User
	if err := database.From(ctx, r.db).Where("id = ?", id).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) LockByID(ctx context.Context, id uint64) (*model.User, error) {
	var user model.User
	if err := database.From(ctx, r.db).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Select([]string{"id", "status"}).
		Where("id = ?", id).
		First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) GetByUsername(ctx context.Context, username string) (*model.User, error) {
	var user model.User
	if err := database.From(ctx, r.db).Where("username = ?", username).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) List(ctx context.Context, filter UserFilter) ([]model.User, int64, error) {
	build := func() *gorm.DB {
		query := database.From(ctx, r.db).Model(&model.User{})
		if filter.Keyword != "" {
			like := "%" + filter.Keyword + "%"
			query = query.Where("username LIKE ? OR nickname LIKE ? OR email LIKE ?", like, like, like)
		}
		if filter.Status != nil {
			query = query.Where("status = ?", *filter.Status)
		}
		if filter.Role != nil {
			query = query.Where("role = ?", *filter.Role)
		}
		return query
	}

	var total int64
	if err := build().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []model.User
	if err := build().
		Order("id DESC").
		Offset(filter.Offset).
		Limit(filter.Limit).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// UpdateFields 只更新显式传入的字段，供管理端启用/禁用、授予/撤销管理员使用。
func (r *userRepository) UpdateFields(ctx context.Context, id uint64, fields map[string]any) error {
	return database.From(ctx, r.db).
		Model(&model.User{}).
		Where("id = ?", id).
		Updates(fields).Error
}

func (r *userRepository) Stats(ctx context.Context) (UserStats, error) {
	var stats UserStats
	err := database.From(ctx, r.db).
		Model(&model.User{}).
		Select(`COUNT(*) AS total,
			COUNT(CASE WHEN status = ? THEN 1 END) AS active,
			COUNT(CASE WHEN role = ? THEN 1 END) AS admins`,
			model.UserStatusActive, model.UserRoleAdmin).
		Scan(&stats).Error
	return stats, err
}
