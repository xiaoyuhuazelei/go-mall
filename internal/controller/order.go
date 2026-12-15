package controller

import (
	"strings"

	"github.com/gin-gonic/gin"

	"mall/internal/dto"
	"mall/internal/service"
	"mall/pkg/ctxdata"
	"mall/pkg/errs"
	"mall/pkg/response"
)

// OrderController 订单接口，全部需要登录。
type OrderController struct {
	orders *service.OrderService
}

func NewOrderController(orders *service.OrderService) *OrderController {
	return &OrderController{orders: orders}
}

// Create POST /api/v1/orders
func (ctl *OrderController) Create(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var req dto.CreateOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	// Idempotency-Key 由客户端生成（UUID 即可）：同一次「下单意图」重试时保持不变，
	// 服务端据此保证同一用户只产生一笔订单。
	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))

	order, err := ctl.orders.Create(c.Request.Context(), userID, req, idempotencyKey)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewOrderResp(order))
}

// List GET /api/v1/orders
func (ctl *OrderController) List(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var req dto.OrderListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "查询参数非法"))
		return
	}

	page := dto.PageReq{Page: req.Page, Size: req.Size}
	page.Normalize()

	list, total, err := ctl.orders.List(c.Request.Context(), userID, req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, dto.NewOrderRespList(list), total, page.Page, page.Size)
}

// AdminList GET /api/v1/admin/orders
func (ctl *OrderController) AdminList(c *gin.Context) {
	var req dto.AdminOrderListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "查询参数非法"))
		return
	}

	page := dto.PageReq{Page: req.Page, Size: req.Size}
	page.Normalize()

	list, total, err := ctl.orders.AdminList(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, dto.NewOrderRespList(list), total, page.Page, page.Size)
}

// AdminGet GET /api/v1/admin/orders/:id
func (ctl *OrderController) AdminGet(c *gin.Context) {
	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "订单 ID 非法"))
		return
	}

	order, err := ctl.orders.AdminGet(c.Request.Context(), uri.ID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewOrderResp(order))
}

// Get GET /api/v1/orders/:id
func (ctl *OrderController) Get(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "订单 ID 非法"))
		return
	}

	order, err := ctl.orders.Get(c.Request.Context(), userID, uri.ID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewOrderResp(order))
}

// Cancel POST /api/v1/orders/:id/cancel
func (ctl *OrderController) Cancel(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "订单 ID 非法"))
		return
	}

	if err := ctl.orders.Cancel(c.Request.Context(), userID, uri.ID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// PayCallback POST /api/v1/payments/callback
// 支付网关回调：不做用户鉴权，身份由 PaySignature 中间件保证，重放由时间戳窗口限制。
// 只要返回 2xx，网关就认为已收到；业务失败用 4xx/5xx 让网关重试或人工介入。
func (ctl *OrderController) PayCallback(c *gin.Context) {
	var req dto.PaymentCallbackReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	if err := ctl.orders.HandlePaymentCallback(c.Request.Context(), req); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// ConfirmReceipt POST /api/v1/orders/:id/confirm
func (ctl *OrderController) ConfirmReceipt(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "订单 ID 非法"))
		return
	}

	if err := ctl.orders.ConfirmReceipt(c.Request.Context(), userID, uri.ID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// Ship POST /api/v1/admin/orders/:id/ship
func (ctl *OrderController) Ship(c *gin.Context) {
	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "订单 ID 非法"))
		return
	}

	if err := ctl.orders.Ship(c.Request.Context(), uri.ID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// Pay POST /api/v1/orders/:id/pay
func (ctl *OrderController) Pay(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "订单 ID 非法"))
		return
	}

	if err := ctl.orders.Pay(c.Request.Context(), userID, uri.ID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}
