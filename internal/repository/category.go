package repository

import (
	"context"

	"gorm.io/gorm"

	"mall/internal/model"
	"mall/pkg/database"
)

// CategoryRepository 分类数据访问。
type CategoryRepository interface {
	Create(ctx context.Context, category *model.Category) error
	GetByID(ctx context.Context, id uint64) (*model.Category, error)
	GetByNameAndParent(ctx context.Context, name string, parentID uint64) (*model.Category, error)
	Update(ctx context.Context, id uint64, fields map[string]any) error
	Delete(ctx context.Context, id uint64) error
	List(ctx context.Context) ([]model.Category, error)
	CountChildren(ctx context.Context, parentID uint64) (int64, error)
}

type categoryRepository struct {
	db *gorm.DB
}

func NewCategoryRepository(db *gorm.DB) CategoryRepository {
	return &categoryRepository{db: db}
}

func (r *categoryRepository) Create(ctx context.Context, category *model.Category) error {
	return database.From(ctx, r.db).Create(category).Error
}

func (r *categoryRepository) GetByID(ctx context.Context, id uint64) (*model.Category, error) {
	var category model.Category
	if err := database.From(ctx, r.db).Where("id = ?", id).First(&category).Error; err != nil {
		return nil, err
	}
	return &category, nil
}

func (r *categoryRepository) GetByNameAndParent(ctx context.Context, name string, parentID uint64) (*model.Category, error) {
	var category model.Category
	if err := database.From(ctx, r.db).
		Where("name = ? AND parent_id = ?", name, parentID).
		First(&category).Error; err != nil {
		return nil, err
	}
	return &category, nil
}

func (r *categoryRepository) Update(ctx context.Context, id uint64, fields map[string]any) error {
	return database.From(ctx, r.db).
		Model(&model.Category{}).
		Where("id = ?", id).
		Updates(fields).Error
}

func (r *categoryRepository) Delete(ctx context.Context, id uint64) error {
	return database.From(ctx, r.db).Delete(&model.Category{}, id).Error
}

func (r *categoryRepository) List(ctx context.Context) ([]model.Category, error) {
	var list []model.Category
	if err := database.From(ctx, r.db).
		Order("sort ASC, id ASC").
		Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (r *categoryRepository) CountChildren(ctx context.Context, parentID uint64) (int64, error) {
	var total int64
	if err := database.From(ctx, r.db).
		Model(&model.Category{}).
		Where("parent_id = ?", parentID).
		Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}
