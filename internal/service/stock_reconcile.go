package service

import (
	"context"
	"time"

	"go.uber.org/zap"

	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/logger"
	"mall/pkg/metrics"
	"mall/pkg/stock"
)

// StockReconcileTask 库存对账：按 SKU id 游标把 Redis 可用量单向收敛到 MySQL。
//
// 只做一件事：让闸门的「门槛」不至于比真实库存小太多。它从不修改 MySQL，
// 因此不存在"对账把数据改坏"的可能；收敛方向也只有一个——以 MySQL 为准。
// 商品下架、商品软删、SKU 停用时只删 key，不写回库存。
//
// 游标轮转而不是 OFFSET：每轮取 id > cursor 的一页，取到空页后回到 0。
type StockReconcileTask struct {
	skus     repository.SKURepository
	gate     *stock.Gate
	interval time.Duration
	batch    int
	cursor   uint64 // 上一轮处理到的最大 SKU id
	metrics  *metrics.Metrics
}

// NewStockReconcileTask gate 为 nil 时任务直接返回，不启动。
func NewStockReconcileTask(
	skus repository.SKURepository,
	gate *stock.Gate,
	interval time.Duration,
	batch int,
	m *metrics.Metrics,
) *StockReconcileTask {
	return &StockReconcileTask{
		skus:     skus,
		gate:     gate,
		interval: interval,
		batch:    batch,
		metrics:  m,
	}
}

// Run 阻塞循环，ctx 取消后退出；启动后立即跑一轮，顺带完成闸门预热。
func (t *StockReconcileTask) Run(ctx context.Context) {
	if t.gate == nil {
		return
	}
	logger.L().Info("库存对账任务已启动",
		zap.Duration("interval", t.interval), zap.Int("batch", t.batch))

	timer := time.NewTimer(0)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.L().Info("库存对账任务已停止")
			return
		case <-timer.C:
			t.scanOnce(ctx)
			timer.Reset(t.interval)
		}
	}
}

// scanOnce 处理一页 SKU。失败只打 WARN，下一轮从同一游标继续，不会跳数据。
// 无论成功失败都会上报耗时；只有完整跑完一页才刷新 last_success。
func (t *StockReconcileTask) scanOnce(ctx context.Context) {
	start := time.Now()
	fixed, success := 0, false
	defer func() {
		t.metrics.ReconcileRun(fixed, time.Since(start).Seconds(), success, time.Now().Unix())
	}()

	rows, err := t.skus.ListForStockSync(ctx, t.cursor, t.batch)
	if err != nil {
		logger.L().Warn("库存对账查询失败", zap.Uint64("cursor", t.cursor), zap.Error(err))
		return
	}
	if len(rows) == 0 {
		// 一轮扫完，回到起点
		t.cursor = 0
		success = true
		return
	}

	ids := make([]uint64, 0, len(rows))
	for i := range rows {
		ids = append(ids, rows[i].ID)
	}
	avail, err := t.gate.MGetAvail(ctx, ids)
	if err != nil {
		logger.L().Warn("库存对账读取 Redis 失败", zap.Uint64("cursor", t.cursor), zap.Error(err))
		return
	}

	scanned := 0
	for i := range rows {
		row := rows[i]
		scanned++

		if row.ProductDeleted != 0 ||
			row.ProductStatus != model.ProductStatusOnShelf ||
			row.Status != model.SKUStatusEnabled {
			// 商品下架/软删、SKU 停用都不应保留可售 key
			if _, ok := avail[row.ID]; ok {
				if err := t.gate.Drop(ctx, row.ID); err != nil {
					logger.L().Warn("库存对账删除不可售 SKU key 失败",
						zap.Uint64("product_id", row.ProductID),
						zap.Uint64("sku_id", row.ID), zap.Error(err))
					continue
				}
				fixed++
			}
			continue
		}

		current, ok := avail[row.ID]
		if ok && current == int64(row.Stock) {
			continue
		}
		if err := t.gate.Sync(ctx, row.ID, int64(row.Stock)); err != nil {
			logger.L().Warn("库存对账写入失败",
				zap.Uint64("product_id", row.ProductID),
				zap.Uint64("sku_id", row.ID), zap.Error(err))
			continue
		}
		fixed++
	}

	t.cursor = rows[len(rows)-1].ID
	success = true
	if fixed > 0 {
		logger.L().Info("库存对账收敛完成",
			zap.Uint64("cursor", t.cursor), zap.Int("scanned", scanned), zap.Int("fixed", fixed))
	}
}
