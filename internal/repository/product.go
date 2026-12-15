package repository

import (
	"context"

	"gorm.io/gorm"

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
	Update(ctx context.Context, id uint64, fields map[string]any) error
	Delete(ctx context.Context, id uint64) error
	List(ctx context.Context, filter ProductFilter) ([]model.Product, int64, error)
	CountByCategoryID(ctx context.Context, categoryID uint64) (int64, error)
	ListIDsByCategory(ctx context.Context, categoryID uint64) ([]uint64, error)
	LockStock(ctx context.Context, productID uint64, quantity int) (int64, error)
	ConfirmStock(ctx context.Context, productID uint64, quantity int) (int64, error)
	ReleaseStock(ctx context.Context, productID uint64, quantity int) (int64, error)
	// ListForStockSync 按 id 游标分页取商品，供库存对账全量轮转（只取对账需要的列）。
	ListForStockSync(ctx context.Context, afterID uint64, limit int) ([]model.Product, error)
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
		Where("id = ?", id).
		First(&product).Error; err != nil {
		return nil, err
	}
	return &product, nil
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
	if err := build().
		Preload("Category").
		Order(filter.OrderBy).
		Offset(filter.Offset).
		Limit(filter.Limit).
		Find(&list).Error; err != nil {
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

// ListForStockSync 按 id 游标分页，一次只取对账要用的列。
//
// 用游标而不是 OFFSET：OFFSET 在深分页时要扫描并丢弃前 N 行，
// 商品多了以后每轮对账都会越跑越慢。取到空页时调用方把游标重置为 0。
func (r *productRepository) ListForStockSync(ctx context.Context, afterID uint64, limit int) ([]model.Product, error) {
	var list []model.Product
	err := database.From(ctx, r.db).
		Model(&model.Product{}).
		Select("id", "stock", "status").
		Where("id > ?", afterID).
		Order("id ASC").
		Limit(limit).
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	return list, nil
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

// LockStock 下单锁库存：可售库存 → 锁定库存。
//
// 「判断可售是否充足」和「扣减」压成一条 UPDATE，靠 InnoDB 行锁避免超卖。
// 返回受影响行数，为 0 表示可售库存不足或商品已下架。
func (r *productRepository) LockStock(ctx context.Context, productID uint64, quantity int) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.Product{}).
		Where("id = ? AND status = ? AND stock >= ?", productID, model.ProductStatusOnShelf, quantity).
		Updates(map[string]any{
			"stock":        gorm.Expr("stock - ?", quantity),
			"locked_stock": gorm.Expr("locked_stock + ?", quantity),
		})
	return result.RowsAffected, result.Error
}

// ConfirmStock 支付成功：锁定库存 → 已售（不再动可售库存）。
// 返回 0 说明锁定库存不足，属于数据异常，调用方应回滚。
func (r *productRepository) ConfirmStock(ctx context.Context, productID uint64, quantity int) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.Product{}).
		Where("id = ? AND locked_stock >= ?", productID, quantity).
		Updates(map[string]any{
			"locked_stock": gorm.Expr("locked_stock - ?", quantity),
			"sales":        gorm.Expr("sales + ?", quantity),
		})
	return result.RowsAffected, result.Error
}

// ReleaseStock 取消 / 超时未支付：锁定库存 → 可售库存。
// locked_stock >= ? 让重复释放变成 0 行影响，而不是把库存加成负数。
func (r *productRepository) ReleaseStock(ctx context.Context, productID uint64, quantity int) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.Product{}).
		Where("id = ? AND locked_stock >= ?", productID, quantity).
		Updates(map[string]any{
			"stock":        gorm.Expr("stock + ?", quantity),
			"locked_stock": gorm.Expr("locked_stock - ?", quantity),
		})
	return result.RowsAffected, result.Error
}
