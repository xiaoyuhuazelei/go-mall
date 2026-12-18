package repository

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"mall/internal/model"
	"mall/pkg/database"
)

// ProductFilter 列表查询条件。
// OrderBy 必须由 service 白名单化后再传入，repository 不做校验。
type ProductFilter struct {
	Offset     int
	Limit      int
	Keyword    string
	CategoryID uint64
	// CategoryIDs 非空时优先使用（父分类展开后的全部子孙 id，含自身）
	CategoryIDs []uint64
	MinPrice    *int64
	MaxPrice    *int64
	Status      *int8
	OrderBy     string
	// WithSKUs 管理端列表需要回填 SKU 编辑表单；公开列表不加载，避免无谓放大缓存。
	WithSKUs bool
}

// ProductStats 商品概览统计。
type ProductStats struct {
	Total    int64
	OnShelf  int64
	OffShelf int64
}

// ProductRepository 商品数据访问。
type ProductRepository interface {
	Create(ctx context.Context, product *model.Product) error
	GetByID(ctx context.Context, id uint64) (*model.Product, error)
	// LockByID / LockByIDs 用 SELECT ... FOR UPDATE 锁商品行。
	// 和 SKU 相关的写事务统一先锁商品、再按 id 锁 SKU，避免与订单事务交叉死锁。
	LockByID(ctx context.Context, id uint64) (*model.Product, error)
	LockByIDs(ctx context.Context, ids []uint64) ([]model.Product, error)
	Update(ctx context.Context, id uint64, fields map[string]any) error
	Delete(ctx context.Context, id uint64) error
	List(ctx context.Context, filter ProductFilter) ([]model.Product, int64, error)
	CountByCategoryID(ctx context.Context, categoryID uint64) (int64, error)
	ListIDsByCategory(ctx context.Context, categoryID uint64) ([]uint64, error)
	// Exists 商品是否存在（不含软删除），用于区分「已删除」与「数据不一致」。
	Exists(ctx context.Context, id uint64) (bool, error)
	// Stats 商品总数与上下架数量，供管理端概览使用。
	Stats(ctx context.Context) (ProductStats, error)
}

type productRepository struct {
	db *gorm.DB
}

func NewProductRepository(db *gorm.DB) ProductRepository {
	return &productRepository{db: db}
}

func (r *productRepository) Create(ctx context.Context, product *model.Product) error {
	return database.From(ctx, r.db).Create(product).Error
}

func (r *productRepository) GetByID(ctx context.Context, id uint64) (*model.Product, error) {
	var product model.Product
	if err := database.From(ctx, r.db).
		Preload("Category").
		Preload("SKUs", func(db *gorm.DB) *gorm.DB { return db.Order("id ASC") }).
		Where("id = ?", id).
		First(&product).Error; err != nil {
		return nil, err
	}
	return &product, nil
}

func (r *productRepository) LockByID(ctx context.Context, id uint64) (*model.Product, error) {
	var product model.Product
	if err := database.From(ctx, r.db).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id).
		First(&product).Error; err != nil {
		return nil, err
	}
	return &product, nil
}

func (r *productRepository) LockByIDs(ctx context.Context, ids []uint64) ([]model.Product, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var products []model.Product
	if err := database.From(ctx, r.db).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", ids).
		Order("id ASC").
		Find(&products).Error; err != nil {
		return nil, err
	}
	return products, nil
}

func (r *productRepository) Update(ctx context.Context, id uint64, fields map[string]any) error {
	return database.From(ctx, r.db).
		Model(&model.Product{}).
		Where("id = ?", id).
		Updates(fields).Error
}

func (r *productRepository) Delete(ctx context.Context, id uint64) error {
	return database.From(ctx, r.db).Delete(&model.Product{}, id).Error
}

func (r *productRepository) List(ctx context.Context, filter ProductFilter) ([]model.Product, int64, error) {
	build := func() *gorm.DB {
		query := database.From(ctx, r.db).Model(&model.Product{})
		if filter.Keyword != "" {
			query = query.Where("name LIKE ?", "%"+filter.Keyword+"%")
		}
		if len(filter.CategoryIDs) > 0 {
			// 服务层按分类树展开：选父分类时把子孙分类的商品一起查出来
			query = query.Where("category_id IN ?", filter.CategoryIDs)
		} else if filter.CategoryID > 0 {
			query = query.Where("category_id = ?", filter.CategoryID)
		}
		if filter.MinPrice != nil {
			query = query.Where("price >= ?", *filter.MinPrice)
		}
		if filter.MaxPrice != nil {
			query = query.Where("price <= ?", *filter.MaxPrice)
		}
		if filter.Status != nil {
			query = query.Where("status = ?", *filter.Status)
		}
		return query
	}

	var total int64
	if err := build().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []model.Product
	query := build().
		Preload("Category").
		Order(filter.OrderBy).
		Offset(filter.Offset).
		Limit(filter.Limit)
	if filter.WithSKUs {
		query = query.Preload("SKUs", func(db *gorm.DB) *gorm.DB { return db.Order("id ASC") })
	}
	if err := query.Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (r *productRepository) CountByCategoryID(ctx context.Context, categoryID uint64) (int64, error) {
	var total int64
	if err := database.From(ctx, r.db).
		Model(&model.Product{}).
		Where("category_id = ?", categoryID).
		Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

// ListIDsByCategory 取分类下所有商品 ID，用于批量失效详情缓存。
func (r *productRepository) ListIDsByCategory(ctx context.Context, categoryID uint64) ([]uint64, error) {
	var ids []uint64
	if err := database.From(ctx, r.db).
		Model(&model.Product{}).
		Where("category_id = ?", categoryID).
		Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

// Exists 商品是否存在（GORM 默认过滤软删除）。
// 用于区分「商品已被删除，无处可还」与「locked_stock 不一致」两种 0 行影响。
func (r *productRepository) Exists(ctx context.Context, id uint64) (bool, error) {
	var count int64
	if err := database.From(ctx, r.db).
		Model(&model.Product{}).
		Where("id = ?", id).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *productRepository) Stats(ctx context.Context) (ProductStats, error) {
	var stats ProductStats
	err := database.From(ctx, r.db).
		Model(&model.Product{}).
		Select(`COUNT(*) AS total,
			COUNT(CASE WHEN status = ? THEN 1 END) AS on_shelf,
			COUNT(CASE WHEN status = ? THEN 1 END) AS off_shelf`,
			model.ProductStatusOnShelf, model.ProductStatusOffShelf).
		Scan(&stats).Error
	return stats, err
}
