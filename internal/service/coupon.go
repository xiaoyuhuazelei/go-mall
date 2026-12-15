package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"mall/internal/dto"
	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/database"
	"mall/pkg/errs"
	"mall/pkg/utils"
)

// CouponService 优惠券规则：领取、查询与管理端创建/停发。
// 下单核销与取消退回发生在订单事务内，由 OrderService 调用 CouponRepository 完成。
type CouponService struct {
	db      *gorm.DB
	coupons repository.CouponRepository
}

func NewCouponService(db *gorm.DB, coupons repository.CouponRepository) *CouponService {
	return &CouponService{db: db, coupons: coupons}
}

// ListClaimable 当前用户可见的券：启用中且尚未结束（含未开始，前端展示「未开始」）。
func (s *CouponService) ListClaimable(ctx context.Context, userID uint64) ([]dto.CouponResp, error) {
	now := time.Now()
	list, err := s.coupons.ListClaimable(ctx, now)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询优惠券失败")
	}

	ids := make([]uint64, 0, len(list))
	for i := range list {
		ids = append(ids, list[i].ID)
	}
	claimedIDs, err := s.coupons.ClaimedCouponIDs(ctx, userID, ids)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询已领取优惠券失败")
	}
	claimed := make(map[uint64]bool, len(claimedIDs))
	for _, id := range claimedIDs {
		claimed[id] = true
	}
	return dto.NewCouponRespList(list, claimed), nil
}

// Mine 我的优惠券：state 由服务层统一计算为 available / used / expired。
func (s *CouponService) Mine(ctx context.Context, userID uint64) ([]dto.MyCouponResp, error) {
	list, err := s.coupons.ListUserCoupons(ctx, userID)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询我的优惠券失败")
	}
	return dto.NewMyCouponRespList(list, time.Now()), nil
}

// Claim 领取优惠券：
//   - 条件 UPDATE 原子占库存；
//   - 唯一索引 (user_id, coupon_id) 挡重复领取；
//   - 插入失败（重复/其它错误）时整个事务回滚，已占的库存计数不会留下。
func (s *CouponService) Claim(ctx context.Context, userID, couponID uint64) error {
	now := time.Now()
	return database.Tx(ctx, s.db, func(txCtx context.Context) error {
		affected, err := s.coupons.ClaimStock(txCtx, couponID, now)
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "领取优惠券失败")
		}
		if affected == 0 {
			coupon, err := s.coupons.GetByID(txCtx, couponID)
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return errs.New(errs.CodeCouponNotFound, "")
				}
				return errs.Wrap(err, errs.CodeInternal, "查询优惠券失败")
			}
			switch {
			case coupon.Status != model.CouponStatusEnabled:
				return errs.New(errs.CodeCouponUnavailable, "优惠券已停发")
			case now.Before(coupon.StartAt):
				return errs.New(errs.CodeCouponUnavailable, "优惠券尚未开始领取")
			case now.After(coupon.EndAt):
				return errs.New(errs.CodeCouponUnavailable, "优惠券已过期")
			default:
				return errs.New(errs.CodeCouponSoldOut, "")
			}
		}

		userCoupon := &model.UserCoupon{
			UserID:    userID,
			CouponID:  couponID,
			Status:    model.UserCouponStatusUnused,
			ClaimedAt: now,
		}
		if err := s.coupons.CreateUserCoupon(txCtx, userCoupon); err != nil {
			if repository.IsDuplicateKey(err) {
				return errs.New(errs.CodeCouponAlreadyClaimed, "")
			}
			return errs.Wrap(err, errs.CodeInternal, "领取优惠券失败")
		}
		return nil
	})
}

// AdminList 管理端优惠券列表。
func (s *CouponService) AdminList(ctx context.Context, req dto.AdminCouponListReq) ([]model.Coupon, int64, error) {
	page := dto.PageReq{Page: req.Page, Size: req.Size}
	page.Normalize()

	list, total, err := s.coupons.ListAll(ctx, repository.CouponFilter{
		Status:  req.Status,
		Keyword: strings.TrimSpace(req.Keyword),
		Offset:  page.Offset(),
		Limit:   page.Size,
	})
	if err != nil {
		return nil, 0, errs.Wrap(err, errs.CodeInternal, "查询优惠券失败")
	}
	return list, total, nil
}

// AdminCreate 创建优惠券模板：金额/门槛按元解析成分，并校验 0 < 优惠金额 < 门槛。
func (s *CouponService) AdminCreate(ctx context.Context, req dto.CouponCreateReq) (*model.Coupon, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, errs.New(errs.CodeInvalidParam, "优惠券名称不能为空")
	}

	amount, err := utils.ParsePriceYuan(req.Amount)
	if err != nil || amount <= 0 {
		return nil, errs.New(errs.CodeInvalidParam, "优惠金额必须是大于 0 的金额")
	}
	minOrderAmount, err := utils.ParsePriceYuan(req.MinOrderAmount)
	if err != nil {
		return nil, errs.New(errs.CodeInvalidParam, "使用门槛金额格式不正确")
	}
	if minOrderAmount <= amount {
		return nil, errs.New(errs.CodeInvalidParam, "使用门槛必须大于优惠金额")
	}

	startAt, err := time.Parse(time.RFC3339, strings.TrimSpace(req.StartAt))
	if err != nil {
		return nil, errs.New(errs.CodeInvalidParam, "开始时间格式非法（需 RFC3339）")
	}
	endAt, err := time.Parse(time.RFC3339, strings.TrimSpace(req.EndAt))
	if err != nil {
		return nil, errs.New(errs.CodeInvalidParam, "结束时间格式非法（需 RFC3339）")
	}
	if !startAt.Before(endAt) {
		return nil, errs.New(errs.CodeInvalidParam, "结束时间必须晚于开始时间")
	}
	if !endAt.After(time.Now()) {
		return nil, errs.New(errs.CodeInvalidParam, "结束时间必须晚于当前时间")
	}

	coupon := &model.Coupon{
		Title:          title,
		Amount:         amount,
		MinOrderAmount: minOrderAmount,
		TotalStock:     req.TotalStock,
		IssuedCount:    0,
		StartAt:        startAt,
		EndAt:          endAt,
		Status:         model.CouponStatusEnabled,
	}
	if err := s.coupons.Create(ctx, coupon); err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "创建优惠券失败")
	}
	return coupon, nil
}

// AdminUpdateStatus 停发/恢复发放。已领取的券不受停发影响。
func (s *CouponService) AdminUpdateStatus(ctx context.Context, id uint64, status int8) error {
	if _, err := s.coupons.GetByID(ctx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.New(errs.CodeCouponNotFound, "")
		}
		return errs.Wrap(err, errs.CodeInternal, "查询优惠券失败")
	}
	if _, err := s.coupons.UpdateStatus(ctx, id, status); err != nil {
		return errs.Wrap(err, errs.CodeInternal, "更新优惠券状态失败")
	}
	return nil
}
