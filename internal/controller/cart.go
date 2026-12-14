package controller

import (
	"github.com/gin-gonic/gin"

	"mall/internal/dto"
	"mall/internal/service"
	"mall/pkg/ctxdata"
	"mall/pkg/errs"
	"mall/pkg/response"
)

// CartController 购物车接口，全部需要登录。
type CartController struct {
	cart *service.CartService
}

func NewCartController(cart *service.CartService) *CartController {
	return &CartController{cart: cart}
}

// Add POST /api/v1/cart/items
func (ctl *CartController) Add(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var req dto.AddCartItemReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	item, err := ctl.cart.Add(c.Request.Context(), userID, req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewCartItemResp(item))
}

// List GET /api/v1/cart
func (ctl *CartController) List(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	list, err := ctl.cart.List(c.Request.Context(), userID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewCartItemRespList(list))
}

// UpdateQuantity PUT /api/v1/cart/items/:id
func (ctl *CartController) UpdateQuantity(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "购物车项 ID 非法"))
		return
	}

	var req dto.UpdateCartItemReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	if err := ctl.cart.UpdateQuantity(c.Request.Context(), userID, uri.ID, req.Quantity); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// Remove DELETE /api/v1/cart/items/:id
func (ctl *CartController) Remove(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "购物车项 ID 非法"))
		return
	}

	if err := ctl.cart.Remove(c.Request.Context(), userID, uri.ID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// Clear DELETE /api/v1/cart
func (ctl *CartController) Clear(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	if err := ctl.cart.Clear(c.Request.Context(), userID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}
