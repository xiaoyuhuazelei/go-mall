package repository

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"mall/internal/model"
	"mall/pkg/database"
)

// CartRepository 购物车数据访问。
type CartRepository interface {
	Create(ctx context.Context, item *model.CartItem) error
	GetByUserAndSKU(ctx context.Context, userID, skuID uint64) (*model.CartItem, error)
	GetByUserAndSKUForUpdate(ctx context.Context, userID, skuID uint64) (*model.CartItem, error)
	GetByUserAndID(ctx context.Context, userID, id uint64) (*model.CartItem, error)
	ListByUser(ctx context.Context, userID uint64) ([]model.CartItem, error)
	ListByIDsAndUser(ctx context.Context, userID uint64, ids []uint64) ([]model.CartItem, error)
	ListByIDsAndUserForUpdate(ctx context.Context, userID uint64, ids []uint64) ([]model.CartItem, error)
	UpdateQuantity(ctx context.Context, userID, id uint64, quantity int) (int64, error)
	Delete(ctx context.Context, userID, id uint64) (int64, error)
	DeleteByIDs(ctx context.Context, userID uint64, ids []uint64) (int64, error)
	Clear(ctx context.Context, userID uint64) error
}

type cartRepository struct {
	db *gorm.DB
}

func NewCartRepository(db *gorm.DB) CartRepository {
	return &cartRepository{db: db}
}

func (r *cartRepository) Create(ctx context.Context, item *model.CartItem) error {
	return database.From(ctx, r.db).Create(item).Error
}

func (r *cartRepository) GetByUserAndSKU(ctx context.Context, userID, skuID uint64) (*model.CartItem, error) {
	var item model.CartItem
	if err := database.From(ctx, r.db).
		Where("user_id = ? AND sku_id = ?", userID, skuID).
		First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *cartRepository) GetByUserAndSKUForUpdate(ctx context.Context, userID, skuID uint64) (*model.CartItem, error) {
	var item model.CartItem
	if err := database.From(ctx, r.db).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND sku_id = ?", userID, skuID).
		First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *cartRepository) GetByUserAndID(ctx context.Context, userID, id uint64) (*model.CartItem, error) {
	var item model.CartItem
	if err := database.From(ctx, r.db).
		Where("id = ? AND user_id = ?", id, userID).
		First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *cartRepository) ListByUser(ctx context.Context, userID uint64) ([]model.CartItem, error) {
	var list []model.CartItem
	if err := database.From(ctx, r.db).
		Preload("Product").
		Preload("SKU").
		Where("user_id = ?", userID).
		Order("id ASC").
		Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (r *cartRepository) ListByIDsAndUser(ctx context.Context, userID uint64, ids []uint64) ([]model.CartItem, error) {
	var list []model.CartItem
	if err := database.From(ctx, r.db).
		Preload("Product").
		Preload("SKU").
		Where("user_id = ? AND id IN ?", userID, ids).
		Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (r *cartRepository) ListByIDsAndUserForUpdate(ctx context.Context, userID uint64, ids []uint64) ([]model.CartItem, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var list []model.CartItem
	if err := database.From(ctx, r.db).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND id IN ?", userID, ids).
		Order("id ASC").
		Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (r *cartRepository) UpdateQuantity(ctx context.Context, userID, id uint64, quantity int) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.CartItem{}).
		Where("id = ? AND user_id = ?", id, userID).
		Update("quantity", quantity)
	return result.RowsAffected, result.Error
}

func (r *cartRepository) Delete(ctx context.Context, userID, id uint64) (int64, error) {
	result := database.From(ctx, r.db).
		Where("id = ? AND user_id = ?", id, userID).
		Delete(&model.CartItem{})
	return result.RowsAffected, result.Error
}

func (r *cartRepository) DeleteByIDs(ctx context.Context, userID uint64, ids []uint64) (int64, error) {
	result := database.From(ctx, r.db).
		Where("user_id = ? AND id IN ?", userID, ids).
		Delete(&model.CartItem{})
	return result.RowsAffected, result.Error
}

func (r *cartRepository) Clear(ctx context.Context, userID uint64) error {
	return database.From(ctx, r.db).
		Where("user_id = ?", userID).
		Delete(&model.CartItem{}).Error
}
