package dto

import (
	"time"

	"mall/internal/model"
	"mall/pkg/utils"
)

// CouponCreateReq 管理端创建优惠券。金额与门槛沿用商品价格的「元字符串」格式，服务层转成分。
type CouponCreateReq struct {
	Title          string `json:"title" binding:"required,max=64"`
	Amount         string `json:"amount" binding:"required"`
	MinOrderAmount string `json:"min_order_amount" binding:"required"`
	TotalStock     int    `json:"total_stock" binding:"required,min=1,max=1000000"`
	StartAt        string `json:"start_at" binding:"required"`
	EndAt          string `json:"end_at" binding:"required"`
}

// CouponStatusReq 管理端停发/恢复发放。
// 使用指针区分「字段没传」与「显式传 0（停发）」。
type CouponStatusReq struct {
	Status *int8 `json:"status" binding:"required,oneof=0 1"`
}

// AdminCouponListReq 管理端优惠券列表查询。
type AdminCouponListReq struct {
	Page    int    `form:"page"`
	Size    int    `form:"size"`
	Status  *int8  `form:"status" binding:"omitempty,oneof=0 1"`
	Keyword string `form:"keyword" binding:"max=64"`
}

// CouponResp 优惠券模板响应（用户可领取列表与管理端列表共用）。
type CouponResp struct {
	ID             uint64    `json:"id"`
	Title          string    `json:"title"`
	Amount         string    `json:"amount"`
	MinOrderAmount string    `json:"min_order_amount"`
	TotalStock     int       `json:"total_stock"`
	IssuedCount    int       `json:"issued_count"`
	StartAt        time.Time `json:"start_at"`
	EndAt          time.Time `json:"end_at"`
	Status         int8      `json:"status"`
	Claimed        bool      `json:"claimed"`
	CreatedAt      time.Time `json:"created_at"`
}

func NewCouponResp(coupon *model.Coupon, claimed bool) CouponResp {
	if coupon == nil {
		return CouponResp{}
	}
	return CouponResp{
		ID:             coupon.ID,
		Title:          coupon.Title,
		Amount:         utils.FormatPrice(coupon.Amount),
		MinOrderAmount: utils.FormatPrice(coupon.MinOrderAmount),
		TotalStock:     coupon.TotalStock,
		IssuedCount:    coupon.IssuedCount,
		StartAt:        coupon.StartAt,
		EndAt:          coupon.EndAt,
		Status:         coupon.Status,
		Claimed:        claimed,
		CreatedAt:      coupon.CreatedAt,
	}
}

func NewCouponRespList(list []model.Coupon, claimed map[uint64]bool) []CouponResp {
	out := make([]CouponResp, 0, len(list))
	for i := range list {
		out = append(out, NewCouponResp(&list[i], claimed[list[i].ID]))
	}
	return out
}

// MyCouponResp 用户持有的优惠券。State 由服务端统一计算：available / used / expired。
type MyCouponResp struct {
	ID             uint64     `json:"id"`
	CouponID       uint64     `json:"coupon_id"`
	Title          string     `json:"title"`
	Amount         string     `json:"amount"`
	MinOrderAmount string     `json:"min_order_amount"`
	StartAt        time.Time  `json:"start_at"`
	EndAt          time.Time  `json:"end_at"`
	Status         int8       `json:"status"`
	State          string     `json:"state"`
	OrderID        *uint64    `json:"order_id,omitempty"`
	ClaimedAt      time.Time  `json:"claimed_at"`
	UsedAt         *time.Time `json:"used_at,omitempty"`
}

func NewMyCouponResp(userCoupon *model.UserCoupon, now time.Time) MyCouponResp {
	if userCoupon == nil {
		return MyCouponResp{}
	}
	state := "available"
	if userCoupon.Status == model.UserCouponStatusUsed {
		state = "used"
	} else if userCoupon.Coupon != nil && now.After(userCoupon.Coupon.EndAt) {
		state = "expired"
	}

	resp := MyCouponResp{
		ID:        userCoupon.ID,
		CouponID:  userCoupon.CouponID,
		Status:    userCoupon.Status,
		State:     state,
		OrderID:   userCoupon.OrderID,
		ClaimedAt: userCoupon.ClaimedAt,
		UsedAt:    userCoupon.UsedAt,
	}
	if userCoupon.Coupon != nil {
		resp.Title = userCoupon.Coupon.Title
		resp.Amount = utils.FormatPrice(userCoupon.Coupon.Amount)
		resp.MinOrderAmount = utils.FormatPrice(userCoupon.Coupon.MinOrderAmount)
		resp.StartAt = userCoupon.Coupon.StartAt
		resp.EndAt = userCoupon.Coupon.EndAt
	}
	return resp
}

func NewMyCouponRespList(list []model.UserCoupon, now time.Time) []MyCouponResp {
	out := make([]MyCouponResp, 0, len(list))
	for i := range list {
		out = append(out, NewMyCouponResp(&list[i], now))
	}
	return out
}
