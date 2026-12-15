package repository

import (
	"context"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"mall/internal/model"
	"mall/pkg/database"
)

// OrderFilter 管理端订单列表的查询条件。
type OrderFilter struct {
	UserID  *uint64
	Status  *int8
	Keyword string // 订单号 / 收货人 / 手机号
	Offset  int
	Limit   int
}

// OrderStats 订单概览与今日统计。金额单位均为「分」。
type OrderStats struct {
	Total            int64
	Pending          int64
	Paid             int64
	Canceled         int64
	Shipped          int64
	Completed        int64
	SalesAmount      int64
	TodayOrderTotal  int64
	TodaySalesAmount int64
}

// OrderRepository 订单数据访问。
type OrderRepository interface {
	Create(ctx context.Context, order *model.Order) error
	GetByUserAndID(ctx context.Context, userID, id uint64) (*model.Order, error)
	// GetByID 按主键查询（含明细），供 MQ 消费者等系统侧使用。
	GetByID(ctx context.Context, id uint64) (*model.Order, error)
	// GetByOrderNo 按商户订单号查询（含明细），供支付回调使用。
	GetByOrderNo(ctx context.Context, orderNo string) (*model.Order, error)
	ListByUser(ctx context.Context, userID uint64, status *int8, offset, limit int) ([]model.Order, int64, error)
	// ListAll 管理端订单列表，支持按用户、状态和关键字筛选，不加载明细。
	ListAll(ctx context.Context, filter OrderFilter) ([]model.Order, int64, error)
	// Stats 订单概览与今日统计，todayStart 为本地时区当日零点。
	Stats(ctx context.Context, todayStart time.Time) (OrderStats, error)
	UpdateStatusCAS(ctx context.Context, userID, id uint64, from, to int8) (int64, error)
	MarkPaid(ctx context.Context, userID, id uint64, paidAt time.Time) (int64, error)
	// MarkPaidByOrderNo 支付回调：按商户订单号做 CAS，不校验 user_id（回调方是网关）。
	MarkPaidByOrderNo(ctx context.Context, orderNo string, paidAt time.Time) (int64, error)
	// ListExpiredPending 查询创建时间早于 before 的待支付订单（含明细），按 id 升序。
	ListExpiredPending(ctx context.Context, before time.Time, limit int) ([]model.Order, error)
	// CancelIfPending 系统取消：只把待支付改成已取消，不校验归属。
	CancelIfPending(ctx context.Context, id uint64) (int64, error)
	// GetByUserAndIdempotencyKey 按幂等键查订单，供重复请求回放。
	GetByUserAndIdempotencyKey(ctx context.Context, userID uint64, key string) (*model.Order, error)
}

type orderRepository struct {
	db *gorm.DB
}

func NewOrderRepository(db *gorm.DB) OrderRepository {
	return &orderRepository{db: db}
}

// Create 同时写入订单与明细（依赖 GORM 关联，事务由上层控制）。
func (r *orderRepository) Create(ctx context.Context, order *model.Order) error {
	return database.From(ctx, r.db).Create(order).Error
}

func (r *orderRepository) GetByUserAndID(ctx context.Context, userID, id uint64) (*model.Order, error) {
	var order model.Order
	if err := database.From(ctx, r.db).
		Preload("Items").
		Where("id = ? AND user_id = ?", id, userID).
		First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

// GetByID 按主键查询订单（含明细），供 MQ 消费者等系统侧使用。
func (r *orderRepository) GetByID(ctx context.Context, id uint64) (*model.Order, error) {
	var order model.Order
	if err := database.From(ctx, r.db).
		Preload("Items").
		Where("id = ?", id).
		First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

// GetByOrderNo 按商户订单号查询（含明细）。order_no 有唯一索引，查询不会走全表。
func (r *orderRepository) GetByOrderNo(ctx context.Context, orderNo string) (*model.Order, error) {
	var order model.Order
	if err := database.From(ctx, r.db).
		Preload("Items").
		Where("order_no = ?", orderNo).
		First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

func (r *orderRepository) ListByUser(ctx context.Context, userID uint64, status *int8, offset, limit int) ([]model.Order, int64, error) {
	build := func() *gorm.DB {
		query := database.From(ctx, r.db).Model(&model.Order{}).Where("user_id = ?", userID)
		if status != nil {
			query = query.Where("status = ?", *status)
		}
		return query
	}

	var total int64
	if err := build().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []model.Order
	if err := build().
		Order("id DESC").
		Offset(offset).
		Limit(limit).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (r *orderRepository) ListAll(ctx context.Context, filter OrderFilter) ([]model.Order, int64, error) {
	build := func() *gorm.DB {
		query := database.From(ctx, r.db).Model(&model.Order{})
		if filter.UserID != nil {
			query = query.Where("user_id = ?", *filter.UserID)
		}
		if filter.Status != nil {
			query = query.Where("status = ?", *filter.Status)
		}
		if filter.Keyword != "" {
			like := "%" + filter.Keyword + "%"
			query = query.Where("order_no LIKE ? OR receiver_name LIKE ? OR receiver_phone LIKE ?", like, like, like)
		}
		return query
	}

	var total int64
	if err := build().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []model.Order
	if err := build().
		Order("id DESC").
		Offset(filter.Offset).
		Limit(filter.Limit).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (r *orderRepository) Stats(ctx context.Context, todayStart time.Time) (OrderStats, error) {
	var stats OrderStats
	err := database.From(ctx, r.db).
		Model(&model.Order{}).
		Select(`COUNT(*) AS total,
			COUNT(CASE WHEN status = ? THEN 1 END) AS pending,
			COUNT(CASE WHEN status = ? THEN 1 END) AS paid,
			COUNT(CASE WHEN status = ? THEN 1 END) AS canceled,
			COUNT(CASE WHEN status = ? THEN 1 END) AS shipped,
			COUNT(CASE WHEN status = ? THEN 1 END) AS completed,
			COALESCE(SUM(CASE WHEN status IN (?, ?, ?) THEN total_amount ELSE 0 END), 0) AS sales_amount,
			COUNT(CASE WHEN created_at >= ? THEN 1 END) AS today_order_total,
			COALESCE(SUM(CASE WHEN status IN (?, ?, ?) AND created_at >= ? THEN total_amount ELSE 0 END), 0) AS today_sales_amount`,
			model.OrderStatusPending, model.OrderStatusPaid, model.OrderStatusCanceled,
			model.OrderStatusShipped, model.OrderStatusCompleted,
			model.OrderStatusPaid, model.OrderStatusShipped, model.OrderStatusCompleted, todayStart,
			model.OrderStatusPaid, model.OrderStatusShipped, model.OrderStatusCompleted, todayStart).
		Scan(&stats).Error
	return stats, err
}

// UpdateStatusCAS 状态机更新：只有当前状态为 from 时才会改成 to。
func (r *orderRepository) UpdateStatusCAS(ctx context.Context, userID, id uint64, from, to int8) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.Order{}).
		Where("id = ? AND user_id = ? AND status = ?", id, userID, from).
		Update("status", to)
	return result.RowsAffected, result.Error
}

// MarkPaid 支付：只有待支付订单能被改成已支付，同时写入支付时间。
func (r *orderRepository) MarkPaid(ctx context.Context, userID, id uint64, paidAt time.Time) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.Order{}).
		Where("id = ? AND user_id = ? AND status = ?", id, userID, model.OrderStatusPending).
		Updates(map[string]any{
			"status":  model.OrderStatusPaid,
			"paid_at": paidAt,
		})
	return result.RowsAffected, result.Error
}

// MarkPaidByOrderNo 支付回调：按商户订单号做 CAS，不校验 user_id。
// 与 MarkPaid 一样保留状态条件，并发重复回调只会有一次 affected=1。
func (r *orderRepository) MarkPaidByOrderNo(ctx context.Context, orderNo string, paidAt time.Time) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.Order{}).
		Where("order_no = ? AND status = ?", orderNo, model.OrderStatusPending).
		Updates(map[string]any{
			"status":  model.OrderStatusPaid,
			"paid_at": paidAt,
		})
	return result.RowsAffected, result.Error
}

// ListExpiredPending 查询创建时间早于 before 的待支付订单，带明细，按 id 升序。
// 走 idx_status_created 索引；limit 控制单轮扫描量，避免深分页和长事务。
func (r *orderRepository) ListExpiredPending(ctx context.Context, before time.Time, limit int) ([]model.Order, error) {
	var list []model.Order
	err := database.From(ctx, r.db).
		Preload("Items").
		Where("status = ? AND created_at < ?", model.OrderStatusPending, before).
		Order("id ASC").
		Limit(limit).
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	return list, nil
}

// CancelIfPending 系统取消：只对仍处于待支付的订单生效，不校验归属。
// 返回 0 表示订单已被支付或已被取消，调用方应跳过库存释放。
func (r *orderRepository) CancelIfPending(ctx context.Context, id uint64) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.Order{}).
		Where("id = ? AND status = ?", id, model.OrderStatusPending).
		Update("status", model.OrderStatusCanceled)
	return result.RowsAffected, result.Error
}

// GetByUserAndIdempotencyKey 按「用户 + 幂等键」查订单，用于重复请求回放。
// 依赖 uk_user_idem，查不到返回 gorm.ErrRecordNotFound。
func (r *orderRepository) GetByUserAndIdempotencyKey(ctx context.Context, userID uint64, key string) (*model.Order, error) {
	var order model.Order
	if err := database.From(ctx, r.db).
		Preload("Items").
		Where("user_id = ? AND idempotency_key = ?", userID, key).
		First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

// IsDuplicateKey 判断是否为 MySQL 唯一键冲突（1062）。
//
// 幂等键的最终一致性靠 uk_user_idem 兜底：Redis 抢锁被绕过（宕机/清库/过期）时，
// 并发插入会有一个事务拿到 1062，这里识别出来回查已有订单即可，不能当 500 抛出去。
func IsDuplicateKey(err error) bool {
	var myErr *mysql.MySQLError
	if errors.As(err, &myErr) {
		return myErr.Number == 1062
	}
	return false
}
