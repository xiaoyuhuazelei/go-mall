package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"mall/internal/model"
	"mall/pkg/database"
)

// CouponFilter 管理端优惠券列表筛选。
type CouponFilter struct {
	Status  *int8
	Keyword string
	Offset  int
	Limit   int
}

// CouponRepository 优惠券模板与用户持券的数据访问。
type CouponRepository interface {
	ListClaimable(ctx context.Context, now time.Time) ([]model.Coupon, error)
	ListAll(ctx context.Context, filter CouponFilter) ([]model.Coupon, int64, error)
	GetByID(ctx context.Context, id uint64) (*model.Coupon, error)
	Create(ctx context.Context, coupon *model.Coupon) error
	UpdateStatus(ctx context.Context, id uint64, status int8) (int64, error)
	ClaimStock(ctx context.Context, id uint64, now time.Time) (int64, error)

	CreateUserCoupon(ctx context.Context, userCoupon *model.UserCoupon) error
	GetUserCoupon(ctx context.Context, userID, id uint64) (*model.UserCoupon, error)
	ListUserCoupons(ctx context.Context, userID uint64) ([]model.UserCoupon, error)
	ClaimedCouponIDs(ctx context.Context, userID uint64, couponIDs []uint64) ([]uint64, error)
	ConsumeUserCoupon(ctx context.Context, userID, id, orderID uint64, now time.Time) (int64, error)
	ReleaseByOrder(ctx context.Context, orderID uint64) (int64, error)
}

type couponRepository struct {
	db *gorm.DB
}

func NewCouponRepository(db *gorm.DB) CouponRepository {
	return &couponRepository{db: db}
}

func (r *couponRepository) ListClaimable(ctx context.Context, now time.Time) ([]model.Coupon, error) {
	var list []model.Coupon
	if err := database.From(ctx, r.db).
		Where("status = ? AND end_at >= ?", model.CouponStatusEnabled, now).
		Order("start_at ASC").
		Order("id DESC").
		Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (r *couponRepository) ListAll(ctx context.Context, filter CouponFilter) ([]model.Coupon, int64, error) {
	build := func() *gorm.DB {
		query := database.From(ctx, r.db).Model(&model.Coupon{})
		if filter.Status != nil {
			query = query.Where("status = ?", *filter.Status)
		}
		if filter.Keyword != "" {
			query = query.Where("title LIKE ?", "%"+filter.Keyword+"%")
		}
		return query
	}

	var total int64
	if err := build().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []model.Coupon
	if err := build().
		Order("id DESC").
		Offset(filter.Offset).
		Limit(filter.Limit).
		Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (r *couponRepository) GetByID(ctx context.Context, id uint64) (*model.Coupon, error) {
	var coupon model.Coupon
	if err := database.From(ctx, r.db).First(&coupon, id).Error; err != nil {
		return nil, err
	}
	return &coupon, nil
}

func (r *couponRepository) Create(ctx context.Context, coupon *model.Coupon) error {
	return database.From(ctx, r.db).Create(coupon).Error
}

func (r *couponRepository) UpdateStatus(ctx context.Context, id uint64, status int8) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.Coupon{}).
		Where("id = ?", id).
		Update("status", status)
	return result.RowsAffected, result.Error
}

// ClaimStock 原子占库存：只有启用、在领取窗口内且还有余量才 +1。
// 条件 UPDATE 在 MySQL 行锁下天然串行，服务层不需要先 SELECT 再判断。
func (r *couponRepository) ClaimStock(ctx context.Context, id uint64, now time.Time) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.Coupon{}).
		Where("id = ? AND status = ? AND start_at <= ? AND end_at >= ? AND issued_count < total_stock",
			id, model.CouponStatusEnabled, now, now).
		Update("issued_count", gorm.Expr("issued_count + 1"))
	return result.RowsAffected, result.Error
}

func (r *couponRepository) CreateUserCoupon(ctx context.Context, userCoupon *model.UserCoupon) error {
	return database.From(ctx, r.db).Create(userCoupon).Error
}

func (r *couponRepository) GetUserCoupon(ctx context.Context, userID, id uint64) (*model.UserCoupon, error) {
	var userCoupon model.UserCoupon
	if err := database.From(ctx, r.db).
		Preload("Coupon").
		Where("id = ? AND user_id = ?", id, userID).
		First(&userCoupon).Error; err != nil {
		return nil, err
	}
	return &userCoupon, nil
}

func (r *couponRepository) ListUserCoupons(ctx context.Context, userID uint64) ([]model.UserCoupon, error) {
	var list []model.UserCoupon
	if err := database.From(ctx, r.db).
		Preload("Coupon").
		Where("user_id = ?", userID).
		Order("id DESC").
		Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (r *couponRepository) ClaimedCouponIDs(ctx context.Context, userID uint64, couponIDs []uint64) ([]uint64, error) {
	if len(couponIDs) == 0 {
		return nil, nil
	}
	var ids []uint64
	if err := database.From(ctx, r.db).
		Model(&model.UserCoupon{}).
		Where("user_id = ? AND coupon_id IN ?", userID, couponIDs).
		Pluck("coupon_id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

// ConsumeUserCoupon 把未使用的券原子标记为已使用并绑定订单。
// 同一张券被两个订单同时使用时，只有一个 UPDATE 能命中 status=0，另一个返回 0 行并回滚。
func (r *couponRepository) ConsumeUserCoupon(ctx context.Context, userID, id, orderID uint64, now time.Time) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.UserCoupon{}).
		Where("id = ? AND user_id = ? AND status = ?", id, userID, model.UserCouponStatusUnused).
		Updates(map[string]any{
			"status":   model.UserCouponStatusUsed,
			"order_id": orderID,
			"used_at":  now,
		})
	return result.RowsAffected, result.Error
}

// ReleaseByOrder 取消订单时退回优惠券；条件带上 status=1 保证重复取消也不会二次释放。
func (r *couponRepository) ReleaseByOrder(ctx context.Context, orderID uint64) (int64, error) {
	result := database.From(ctx, r.db).
		Model(&model.UserCoupon{}).
		Where("order_id = ? AND status = ?", orderID, model.UserCouponStatusUsed).
		Updates(map[string]any{
			"status":   model.UserCouponStatusUnused,
			"order_id": nil,
			"used_at":  nil,
		})
	return result.RowsAffected, result.Error
}
