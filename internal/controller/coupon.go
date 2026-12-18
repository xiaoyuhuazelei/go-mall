package controller

import (
	"github.com/gin-gonic/gin"

	"mall/internal/dto"
	"mall/internal/service"
	"mall/pkg/ctxdata"
	"mall/pkg/errs"
	"mall/pkg/response"
)

// CouponController 优惠券接口：用户领券/我的券，以及管理端创建/列表/停发。
type CouponController struct {
	coupons *service.CouponService
}

func NewCouponController(coupons *service.CouponService) *CouponController {
	return &CouponController{coupons: coupons}
}

// List GET /api/v1/coupons
func (ctl *CouponController) List(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	list, err := ctl.coupons.ListClaimable(c.Request.Context(), userID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, list)
}

// Claim POST /api/v1/coupons/:id/claim
func (ctl *CouponController) Claim(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "优惠券 ID 非法"))
		return
	}

	if err := ctl.coupons.Claim(c.Request.Context(), userID, uri.ID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// Mine GET /api/v1/coupons/mine
func (ctl *CouponController) Mine(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	list, err := ctl.coupons.Mine(c.Request.Context(), userID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, list)
}

// AdminList GET /api/v1/admin/coupons
func (ctl *CouponController) AdminList(c *gin.Context) {
	var req dto.AdminCouponListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "查询参数非法"))
		return
	}

	page := dto.PageReq{Page: req.Page, Size: req.Size}
	page.Normalize()

	list, total, err := ctl.coupons.AdminList(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, dto.NewCouponRespList(list, nil), total, page.Page, page.Size)
}

// AdminCreate POST /api/v1/admin/coupons
func (ctl *CouponController) AdminCreate(c *gin.Context) {
	var req dto.CouponCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	coupon, err := ctl.coupons.AdminCreate(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewCouponResp(coupon, false))
}

// AdminUpdateStatus PATCH /api/v1/admin/coupons/:id/status
func (ctl *CouponController) AdminUpdateStatus(c *gin.Context) {
	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "优惠券 ID 非法"))
		return
	}

	var req dto.CouponStatusReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	if err := ctl.coupons.AdminUpdateStatus(c.Request.Context(), uri.ID, *req.Status); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}
