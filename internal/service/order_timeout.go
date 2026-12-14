package service

import (
	"context"
	"time"

	"go.uber.org/zap"

	"mall/internal/repository"
	"mall/pkg/logger"
)

// scanTimeout 单轮扫描的超时上限，避免一次扫描长时间占用数据库连接。
const scanTimeout = 30 * time.Second

// OrderTimeoutTask 定时扫描并取消超时未支付的订单。
//
// 设计取舍：
//   - 定时扫表而不是延时队列/MQ：不引入新中间件，故障面最小；
//   - 每张订单一个独立事务：避免一次锁住太多行；
//   - 多实例同时扫描是安全的：取消走状态 CAS，只有一个实例能成功，
//     其余实例拿到 0 行影响直接跳过。不做分布式调度，简单优先。
type OrderTimeoutTask struct {
	orders   repository.OrderRepository
	svc      *OrderService
	timeout  time.Duration
	interval time.Duration
	degraded time.Duration
	batch    int
}

func NewOrderTimeoutTask(
	orders repository.OrderRepository,
	svc *OrderService,
	timeout, interval, degraded time.Duration,
	batch int,
) *OrderTimeoutTask {
	return &OrderTimeoutTask{
		orders:   orders,
		svc:      svc,
		timeout:  timeout,
		interval: interval,
		degraded: degraded,
		batch:    batch,
	}
}

// Run 阻塞运行，直到 ctx 被取消（服务优雅关闭时）。
// MQ 正常时按 interval 兜底；MQ 投递失败或未启用时切到 degraded。
func (t *OrderTimeoutTask) Run(ctx context.Context) {
	logger.L().Info("订单超时扫描已启动",
		zap.Duration("timeout", t.timeout),
		zap.Duration("interval", t.interval),
		zap.Duration("degraded_interval", t.degraded),
		zap.Int("batch", t.batch),
		zap.Bool("mq_healthy", t.svc.MQHealthy()),
	)

	// 启动先扫一轮，覆盖服务重启期间积压的订单
	if err := t.scanOnce(ctx); err != nil {
		logger.L().Warn("启动扫描失败", zap.Error(err))
	}

	for {
		wait := t.interval
		if !t.svc.MQHealthy() {
			wait = t.degraded
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			logger.L().Info("订单超时扫描已停止")
			return
		case <-timer.C:
		}

		if err := t.scanOnce(ctx); err != nil {
			logger.L().Warn("订单超时扫描失败", zap.Error(err))
		}
	}
}

// scanOnce 执行一轮扫描：查超时订单 → 逐单取消（每单独立事务）。
func (t *OrderTimeoutTask) scanOnce(ctx context.Context) error {
	scanCtx, cancel := context.WithTimeout(ctx, scanTimeout)
	defer cancel()

	before := time.Now().Add(-t.timeout)
	orders, err := t.orders.ListExpiredPending(scanCtx, before, t.batch)
	if err != nil {
		return err
	}
	if len(orders) == 0 {
		return nil
	}

	canceled, failed := 0, 0
	for i := range orders {
		// 单张失败不影响其它订单：下一轮扫描会自然重试
		ok, err := t.svc.CancelExpired(scanCtx, &orders[i])
		if err != nil {
			failed++
			logger.L().Warn("取消超时订单失败",
				zap.Uint64("order_id", orders[i].ID), zap.Error(err))
			continue
		}
		if ok {
			canceled++
		}
	}

	// 只有真的处理了订单才值得一条 info；扫到但全部跳过（被并发取消/支付）降到 debug
	if canceled > 0 || failed > 0 {
		logger.L().Info("订单超时扫描完成",
			zap.Int("scanned", len(orders)),
			zap.Int("canceled", canceled),
			zap.Int("failed", failed),
			zap.Int("skipped", len(orders)-canceled-failed),
		)
	} else {
		logger.L().Debug("订单超时扫描完成，全部跳过",
			zap.Int("scanned", len(orders)),
		)
	}
	return nil
}
