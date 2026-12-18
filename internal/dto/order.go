package dto

import (
	"time"

	"mall/internal/model"
	"mall/pkg/utils"
)

// CreateOrderReq 从购物车下单。
// 传 address_id 时用地址簿快照填充收货信息并忽略 receiver_*；不传时沿用原来的三个收货字段。
// user_coupon_id 可选：传了会在订单事务内核销用户优惠券。
type CreateOrderReq struct {
	CartItemIDs     []uint64 `json:"cart_item_ids" binding:"required,min=1,max=50"`
	AddressID       *uint64  `json:"address_id"`
	UserCouponID    *uint64  `json:"user_coupon_id"`
	ReceiverName    string   `json:"receiver_name" binding:"omitempty,max=32"`
	ReceiverPhone   string   `json:"receiver_phone" binding:"omitempty,len=11,numeric"`
	ReceiverAddress string   `json:"receiver_address" binding:"omitempty,max=200"`
	Remark          string   `json:"remark" binding:"max=200"`
}

// PaymentCallbackReq 支付网关回调报文（模拟网关）。
// amount 是「元」字符串，服务端按分与订单金额严格比对。
type PaymentCallbackReq struct {
	OrderNo string `json:"order_no" binding:"required,max=32"`
	TradeNo string `json:"trade_no" binding:"max=64"`
	Amount  string `json:"amount" binding:"required"`
	Status  string `json:"status" binding:"required,oneof=SUCCESS FAILED"`
}

// OrderListReq 订单列表查询。
type OrderListReq struct {
	Page   int   `form:"page"`
	Size   int   `form:"size"`
	Status *int8 `form:"status" binding:"omitempty,oneof=0 1 2 3 4"`
}

// AdminOrderListReq 管理端订单列表查询。
type AdminOrderListReq struct {
	Page    int     `form:"page"`
	Size    int     `form:"size"`
	Status  *int8   `form:"status" binding:"omitempty,oneof=0 1 2 3 4"`
	Keyword string  `form:"keyword" binding:"max=32"` // 订单号 / 收货人 / 手机号
	UserID  *uint64 `form:"user_id"`
}

// OrderItemResp 订单明细。sku_* 是下单时的快照，商品后续改名或调价不影响历史订单。
type OrderItemResp struct {
	ID          uint64 `json:"id"`
	ProductID   uint64 `json:"product_id"`
	SKUID       uint64 `json:"sku_id"`
	SKUCode     string `json:"sku_code"`
	SKUSpec     string `json:"sku_spec"`
	ProductName string `json:"product_name"`
	Price       string `json:"price"`
	Quantity    int    `json:"quantity"`
	Amount      string `json:"amount"`
}

// OrderResp 订单响应。
type OrderResp struct {
	ID              uint64          `json:"id"`
	OrderNo         string          `json:"order_no"`
	UserID          uint64          `json:"user_id"`
	TotalAmount     string          `json:"total_amount"`
	OriginalAmount  string          `json:"original_amount"`
	DiscountAmount  string          `json:"discount_amount"`
	CouponTitle     string          `json:"coupon_title"`
	Status          int8            `json:"status"`
	StatusText      string          `json:"status_text"`
	ReceiverName    string          `json:"receiver_name"`
	ReceiverPhone   string          `json:"receiver_phone"`
	ReceiverAddress string          `json:"receiver_address"`
	Remark          string          `json:"remark"`
	PaidAt          *time.Time      `json:"paid_at,omitempty"`
	Items           []OrderItemResp `json:"items,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
}

func NewOrderResp(order *model.Order) OrderResp {
	if order == nil {
		return OrderResp{}
	}
	items := make([]OrderItemResp, 0, len(order.Items))
	for i := range order.Items {
		item := order.Items[i]
		items = append(items, OrderItemResp{
			ID:          item.ID,
			ProductID:   item.ProductID,
			SKUID:       item.SKUID,
			SKUCode:     item.SKUCode,
			SKUSpec:     item.SKUSpec,
			ProductName: item.ProductName,
			Price:       utils.FormatPrice(item.Price),
			Quantity:    item.Quantity,
			Amount:      utils.FormatPrice(item.Amount),
		})
	}
	return OrderResp{
		ID:              order.ID,
		OrderNo:         order.OrderNo,
		UserID:          order.UserID,
		TotalAmount:     utils.FormatPrice(order.TotalAmount),
		OriginalAmount:  utils.FormatPrice(order.OriginalAmount),
		DiscountAmount:  utils.FormatPrice(order.DiscountAmount),
		CouponTitle:     order.CouponTitle,
		Status:          order.Status,
		StatusText:      model.OrderStatusText(order.Status),
		ReceiverName:    order.ReceiverName,
		ReceiverPhone:   order.ReceiverPhone,
		ReceiverAddress: order.ReceiverAddress,
		Remark:          order.Remark,
		PaidAt:          order.PaidAt,
		Items:           items,
		CreatedAt:       order.CreatedAt,
	}
}

func NewOrderRespList(list []model.Order) []OrderResp {
	out := make([]OrderResp, 0, len(list))
	for i := range list {
		out = append(out, NewOrderResp(&list[i]))
	}
	return out
}
