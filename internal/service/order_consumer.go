package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/logger"
	"mall/pkg/metrics"
	"mall/pkg/mq"
)

// OrderTimeoutConsumer 消费延迟消息并触发超时取消。
//
// 与扫表任务复用 CancelExpired：两者都靠订单状态 CAS 保证同一单只取消一次，
// 因此消息重复投递、消息与扫表并发都是安全的。
type OrderTimeoutConsumer struct {
	orders  repository.OrderRepository
	svc     *OrderService
	timeout time.Duration
	metrics *metrics.Metrics
}

func NewOrderTimeoutConsumer(
	orders repository.OrderRepository,
	svc *OrderService,
	timeout time.Duration,
	m *metrics.Metrics,
) *OrderTimeoutConsumer {
	return &OrderTimeoutConsumer{orders: orders, svc: svc, timeout: timeout, metrics: m}
}

// Handle 消费一条超时消息，并记录消费结果与耗时。
func (c *OrderTimeoutConsumer) Handle(ctx context.Context, msg mq.Message) error {
	start := time.Now()
	err := c.handle(ctx, msg)
	if err != nil {
		c.metrics.MQMessage("consume", "error")
	} else {
		c.metrics.MQMessage("consume", "success")
	}
	c.metrics.MQConsume(time.Since(start).Seconds())
	return err
}

// handle 实际处理逻辑。
// 返回 error 表示让 RocketMQ 重投（默认最多 16 次，之后进入死信队列）。
func (c *OrderTimeoutConsumer) handle(ctx context.Context, msg mq.Message) error {
	var payload struct {
		OrderID uint64 `json:"order_id"`
	}
	if err := json.Unmarshal(msg.Body, &payload); err != nil || payload.OrderID == 0 {
		// 脏消息直接确认，避免无意义的重试风暴
		logger.L().Warn("订单超时消息格式非法，已丢弃", zap.ByteString("body", msg.Body))
		return nil
	}

	order, err := c.orders.GetByID(ctx, payload.OrderID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil // 订单已被清理，无需处理
		}
		return err
	}
	if order.Status != model.OrderStatusPending {
		return nil // 已支付/已取消，幂等跳过
	}

	// 消息可能早于超时时间到达（人工把 delay_level 配小了），此时交给扫表兜底
	if now := time.Now(); now.Before(order.CreatedAt.Add(c.timeout)) {
		logger.L().Debug("超时消息早于预期，交给扫表兜底",
			zap.Uint64("order_id", order.ID),
			zap.Time("expected_after", order.CreatedAt.Add(c.timeout)))
		return nil
	}

	ok, err := c.svc.CancelExpired(ctx, order)
	if err != nil {
		return err
	}
	if ok {
		// 单条取消属于高频事件：降到 debug，聚合口径看 mall_orders_canceled_total
		logger.L().Debug("延迟消息取消订单成功",
			zap.Uint64("order_id", order.ID), zap.String("order_no", order.OrderNo))
	}
	return nil
}
