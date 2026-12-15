package dto

import "time"

// DashboardResp 管理后台数据概览。
// 金额字段沿用项目约定，以「元」字符串返回。
type DashboardResp struct {
	UserTotal  int64 `json:"user_total"`
	UserActive int64 `json:"user_active"`
	UserAdmins int64 `json:"user_admins"`

	ProductTotal    int64 `json:"product_total"`
	ProductOnShelf  int64 `json:"product_on_shelf"`
	ProductOffShelf int64 `json:"product_off_shelf"`

	OrderTotal     int64 `json:"order_total"`
	OrderPending   int64 `json:"order_pending"`
	OrderPaid      int64 `json:"order_paid"`
	OrderCanceled  int64 `json:"order_canceled"`
	OrderShipped   int64 `json:"order_shipped"`
	OrderCompleted int64 `json:"order_completed"`

	SalesAmount      string `json:"sales_amount"`
	TodayOrderTotal  int64  `json:"today_order_total"`
	TodaySalesAmount string `json:"today_sales_amount"`

	RecentOrders []OrderResp `json:"recent_orders"`
	GeneratedAt  time.Time   `json:"generated_at"`
}
