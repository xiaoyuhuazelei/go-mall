package service

import (
	"context"
	"time"

	"mall/internal/dto"
	"mall/internal/repository"
	"mall/pkg/errs"
	"mall/pkg/utils"
)

// DashboardService 汇总管理端首页指标。
type DashboardService struct {
	users    repository.UserRepository
	products repository.ProductRepository
	orders   repository.OrderRepository
}

func NewDashboardService(
	users repository.UserRepository,
	products repository.ProductRepository,
	orders repository.OrderRepository,
) *DashboardService {
	return &DashboardService{users: users, products: products, orders: orders}
}

// Overview 返回用户、商品、订单与销售额概览，以及最近 5 笔订单。
func (s *DashboardService) Overview(ctx context.Context) (*dto.DashboardResp, error) {
	userStats, err := s.users.Stats(ctx)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询用户统计失败")
	}

	productStats, err := s.products.Stats(ctx)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询商品统计失败")
	}

	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	orderStats, err := s.orders.Stats(ctx, todayStart)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询订单统计失败")
	}

	recent, _, err := s.orders.ListAll(ctx, repository.OrderFilter{Offset: 0, Limit: 5})
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询最近订单失败")
	}

	return &dto.DashboardResp{
		UserTotal:  userStats.Total,
		UserActive: userStats.Active,
		UserAdmins: userStats.Admins,

		ProductTotal:    productStats.Total,
		ProductOnShelf:  productStats.OnShelf,
		ProductOffShelf: productStats.OffShelf,

		OrderTotal:     orderStats.Total,
		OrderPending:   orderStats.Pending,
		OrderPaid:      orderStats.Paid,
		OrderCanceled:  orderStats.Canceled,
		OrderShipped:   orderStats.Shipped,
		OrderCompleted: orderStats.Completed,

		SalesAmount:      utils.FormatPrice(orderStats.SalesAmount),
		TodayOrderTotal:  orderStats.TodayOrderTotal,
		TodaySalesAmount: utils.FormatPrice(orderStats.TodaySalesAmount),

		RecentOrders: dto.NewOrderRespList(recent),
		GeneratedAt:  now,
	}, nil
}
