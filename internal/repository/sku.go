package repository

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"mall/internal/model"
	"mall/pkg/database"
)

// StockSyncSKU 库存对账需要的 SKU 与商品状态视图。
// ProductDeleted 用 0/1 表达，兼容商品被硬删除（LEFT JOIN 不到）和软删除两种情况。
type StockSyncSKU struct {
	ID             uint64
	ProductID      uint64
	Stock          int
	Status         int8
	ProductStatus  int8
	ProductDeleted int
}

// SKURepository SKU 数据访问。
type SKURepository interface {
	Create(ctx context.Context, sku *model.ProductSKU) error
	GetByID(ctx context.Context, id uint64) (*model.ProductSKU, error)
	// GetDefaultForProduct 取启用 SKU：优先 is_default，其次 id 最小，兼容旧客户端只传 product_id。
	GetDefaultForProduct(ctx context.Context, productID uint64) (*model.ProductSKU, error)
	// ListByProductIDForUpdate 锁商品下全部 SKU（含停用），供后台编辑与聚合重算。
	ListByProductIDForUpdate(ctx context.Context, productID uint64) ([]model.ProductSKU, error)
	// ListByIDsForUpdate 按 id 升序锁 SKU，供订单事务使用；必须已先锁商品行。
	ListByIDsForUpdate(ctx context.Context, ids []uint64) ([]model.ProductSKU, error)
	UpdateByID(ctx context.Context, id uint64, fields map[string]any) error
	// LockStock 下单锁库存：可售 → 锁定；返回 0 表示库存不足或 SKU 已停用。
	LockStock(ctx context.Context, skuID uint64, quantity int) (int64, error)
	// ConfirmStock 支付成功：锁定 → 销量。
	ConfirmStock(ctx context.Context, skuID uint64, quantity int) (int64, error)
	// ReleaseStock 取消/超时：锁定 → 可售。
	ReleaseStock(ctx context.Context, skuID uint64, quantity int) (int64, error)
	Exists(ctx context.Context, id uint64) (bool, error)
	// ListForStockSync 按 SKU id 游标分页，一次取对账所需列。
	ListForStockSync(ctx context.Context, afterID uint64, limit int) ([]StockSyncSKU, error)
}

type skuRepository struct {
	db *gorm.DB
}

func NewSKURepository(db *gorm.DB) SKURepository {
	return &skuRepository{db: db}
}

func (r *skuRepository) Create(ctx context.Context, sku *model.ProductSKU) error {
	return database.From(ctx, r.db).Create(sku).Error
}

func (r *skuRepository) GetByID(ctx context.Context, id uint64) (*model.ProductSKU, error) {
	var sku model.ProductSKU
	if err := database.From(ctx, r.db).Where("id = ?", id).First(&sku).Error; err != nil {
		return nil, err
	}
	return &sku, nil
}

func (r *skuRepository) GetDefaultForProduct(ctx context.Context, productID uint64) (*model.ProductSKU, error) {
	var sku model.ProductSKU
	if err := database.From(ctx, r.db).
		Where("product_id = ? AND status = ?", productID, model.SKUStatusEnabled).
		Order("is_default DESC, id ASC").
		First(&sku).Error; err != nil {
		return nil, err
	}
	return &sku, nil
}

func (r *skuRepository) ListByProductIDForUpdate(ctx context.Context, productID uint64) ([]model.ProductSKU, error) {
	var list []model.ProductSKU
	if err := database.From(ctx, r.db).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("product_id = ?", productID).
		Order("id ASC").
		Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (r *skuRepository) ListByIDsForUpdate(ctx context.Context, ids []uint64) ([]model.ProductSKU, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var list []model.ProductSKU
	if err := database.From(ctx, r.db).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", ids).
		Order("id ASC").
		Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (r *skuRepository) UpdateByID(ctx context.Context, id uint64, fields map[string]any) error {
	return database.From(ctx, r.db).
		Model(&model.ProductSKU{}).
		Where("id = ?", id).
		Updates(fields).Error
}

func (r *skuRepository) LockStock(ctx context.Context, skuID uint64, quantity int) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.ProductSKU{}).
		Where("id = ? AND status = ? AND stock >= ?", skuID, model.SKUStatusEnabled, quantity).
		Updates(map[string]any{
			"stock":        gorm.Expr("stock - ?", quantity),
			"locked_stock": gorm.Expr("locked_stock + ?", quantity),
		})
	return result.RowsAffected, result.Error
}

func (r *skuRepository) ConfirmStock(ctx context.Context, skuID uint64, quantity int) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.ProductSKU{}).
		Where("id = ? AND locked_stock >= ?", skuID, quantity).
		Updates(map[string]any{
			"locked_stock": gorm.Expr("locked_stock - ?", quantity),
			"sales":        gorm.Expr("sales + ?", quantity),
		})
	return result.RowsAffected, result.Error
}

func (r *skuRepository) ReleaseStock(ctx context.Context, skuID uint64, quantity int) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.ProductSKU{}).
		Where("id = ? AND locked_stock >= ?", skuID, quantity).
		Updates(map[string]any{
			"stock":        gorm.Expr("stock + ?", quantity),
			"locked_stock": gorm.Expr("locked_stock - ?", quantity),
		})
	return result.RowsAffected, result.Error
}

func (r *skuRepository) Exists(ctx context.Context, id uint64) (bool, error) {
	var count int64
	if err := database.From(ctx, r.db).
		Model(&model.ProductSKU{}).
		Where("id = ?", id).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *skuRepository) ListForStockSync(ctx context.Context, afterID uint64, limit int) ([]StockSyncSKU, error) {
	var list []StockSyncSKU
	err := database.From(ctx, r.db).
		Table("product_skus AS s").
		Select(`s.id, s.product_id, s.stock, s.status,
			COALESCE(p.status, 0) AS product_status,
			CASE WHEN p.id IS NULL OR p.deleted_at IS NOT NULL THEN 1 ELSE 0 END AS product_deleted`).
		Joins("LEFT JOIN products AS p ON p.id = s.product_id").
		Where("s.id > ?", afterID).
		Order("s.id ASC").
		Limit(limit).
		Scan(&list).Error
	if err != nil {
		return nil, err
	}
	return list, nil
}
