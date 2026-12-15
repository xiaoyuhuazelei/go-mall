package repository

import (
	"context"

	"gorm.io/gorm"

	"mall/internal/model"
	"mall/pkg/database"
)

// AddressRepository 用户收货地址数据访问。
type AddressRepository interface {
	Create(ctx context.Context, address *model.UserAddress) error
	GetByUserAndID(ctx context.Context, userID, id uint64) (*model.UserAddress, error)
	ListByUser(ctx context.Context, userID uint64) ([]model.UserAddress, error)
	CountByUser(ctx context.Context, userID uint64) (int64, error)
	Update(ctx context.Context, userID, id uint64, address *model.UserAddress) (int64, error)
	DeleteByUserAndID(ctx context.Context, userID, id uint64) (int64, error)
	ClearDefault(ctx context.Context, userID uint64) error
	SetDefault(ctx context.Context, userID, id uint64) (int64, error)
	LatestByUser(ctx context.Context, userID uint64) (*model.UserAddress, error)
}

type addressRepository struct {
	db *gorm.DB
}

func NewAddressRepository(db *gorm.DB) AddressRepository {
	return &addressRepository{db: db}
}

func (r *addressRepository) Create(ctx context.Context, address *model.UserAddress) error {
	return database.From(ctx, r.db).Create(address).Error
}

func (r *addressRepository) GetByUserAndID(ctx context.Context, userID, id uint64) (*model.UserAddress, error) {
	var address model.UserAddress
	if err := database.From(ctx, r.db).
		Where("id = ? AND user_id = ?", id, userID).
		First(&address).Error; err != nil {
		return nil, err
	}
	return &address, nil
}

func (r *addressRepository) ListByUser(ctx context.Context, userID uint64) ([]model.UserAddress, error) {
	var list []model.UserAddress
	if err := database.From(ctx, r.db).
		Where("user_id = ?", userID).
		Order("is_default DESC").
		Order("id DESC").
		Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (r *addressRepository) CountByUser(ctx context.Context, userID uint64) (int64, error) {
	var count int64
	if err := database.From(ctx, r.db).
		Model(&model.UserAddress{}).
		Where("user_id = ?", userID).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *addressRepository) Update(ctx context.Context, userID, id uint64, address *model.UserAddress) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.UserAddress{}).
		Where("id = ? AND user_id = ?", id, userID).
		Select("receiver_name", "receiver_phone", "province", "city", "district", "detail", "is_default").
		Updates(address)
	return result.RowsAffected, result.Error
}

func (r *addressRepository) DeleteByUserAndID(ctx context.Context, userID, id uint64) (int64, error) {
	result := database.From(ctx, r.db).
		Where("id = ? AND user_id = ?", id, userID).
		Delete(&model.UserAddress{})
	return result.RowsAffected, result.Error
}

func (r *addressRepository) ClearDefault(ctx context.Context, userID uint64) error {
	return database.From(ctx, r.db).
		Model(&model.UserAddress{}).
		Where("user_id = ? AND is_default = ?", userID, true).
		Update("is_default", false).Error
}

func (r *addressRepository) SetDefault(ctx context.Context, userID, id uint64) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.UserAddress{}).
		Where("id = ? AND user_id = ?", id, userID).
		Update("is_default", true)
	return result.RowsAffected, result.Error
}

func (r *addressRepository) LatestByUser(ctx context.Context, userID uint64) (*model.UserAddress, error) {
	var address model.UserAddress
	if err := database.From(ctx, r.db).
		Where("user_id = ?", userID).
		Order("updated_at DESC").
		Order("id DESC").
		First(&address).Error; err != nil {
		return nil, err
	}
	return &address, nil
}
