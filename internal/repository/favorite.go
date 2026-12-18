package repository

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"mall/internal/model"
	"mall/pkg/database"
)

// FavoriteRepository 用户商品收藏数据访问。
type FavoriteRepository interface {
	Add(ctx context.Context, userID, productID uint64) error
	Remove(ctx context.Context, userID, productID uint64) error
	Exists(ctx context.Context, userID, productID uint64) (bool, error)
	List(ctx context.Context, userID uint64, offset, limit int) ([]model.UserFavorite, int64, error)
}

type favoriteRepository struct {
	db *gorm.DB
}

func NewFavoriteRepository(db *gorm.DB) FavoriteRepository {
	return &favoriteRepository{db: db}
}

// Add 幂等收藏：唯一键冲突时由 MySQL ON DUPLICATE KEY 忽略，不给并发重复请求报错。
func (r *favoriteRepository) Add(ctx context.Context, userID, productID uint64) error {
	return database.From(ctx, r.db).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&model.UserFavorite{UserID: userID, ProductID: productID}).Error
}

// Remove 幂等取消收藏：记录不存在时也返回成功。
func (r *favoriteRepository) Remove(ctx context.Context, userID, productID uint64) error {
	return database.From(ctx, r.db).
		Where("user_id = ? AND product_id = ?", userID, productID).
		Delete(&model.UserFavorite{}).Error
}

func (r *favoriteRepository) Exists(ctx context.Context, userID, productID uint64) (bool, error) {
	var count int64
	if err := database.From(ctx, r.db).
		Model(&model.UserFavorite{}).
		Where("user_id = ? AND product_id = ?", userID, productID).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// List 返回当前用户仍可见的收藏：JOIN products 排除软删除商品；已下架商品保留。
func (r *favoriteRepository) List(ctx context.Context, userID uint64, offset, limit int) ([]model.UserFavorite, int64, error) {
	build := func() *gorm.DB {
		return database.From(ctx, r.db).
			Model(&model.UserFavorite{}).
			Joins("JOIN products ON products.id = user_favorites.product_id AND products.deleted_at IS NULL").
			Where("user_favorites.user_id = ?", userID)
	}

	var total int64
	if err := build().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []model.UserFavorite
	if err := build().
		Select("user_favorites.*").
		Preload("Product.Category").
		Order("user_favorites.created_at DESC").
		Order("user_favorites.id DESC").
		Offset(offset).
		Limit(limit).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}
