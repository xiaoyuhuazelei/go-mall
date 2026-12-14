// Package stock 实现库存准入闸门：用 Redis 原子扣减挡掉绝大多数无效下单请求。
//
// 定位：MySQL 是唯一权威，Redis 只是门槛。
//   - Redis 异常 / key 未预热 → 一律放行（fail-open），由 MySQL 条件更新兜底；
//   - Redis 只会在「偏小」方向造成少卖，由对账任务单向收敛到 MySQL 值；
//   - 业务正确性（不超卖）不依赖本包任何一次调用成功。
package stock

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"mall/pkg/logger"
	"mall/pkg/metrics"
)

// Item 单个商品的占用数量。
type Item struct {
	ProductID uint64
	Quantity  int
}

// ScriptRunner 只暴露 EVAL：复用 cache.Client 的连接池，不额外建 Redis 客户端。
type ScriptRunner interface {
	Eval(ctx context.Context, script string, keys []string, args ...any) *redis.Cmd
}

// Gate 库存准入闸门。
type Gate struct {
	r          ScriptRunner
	keyPrefix  string
	reserveTTL time.Duration
	m          *metrics.Metrics
}

// New 构造闸门。r 为 nil 时返回 nil，调用方按「闸门未启用」处理。
func New(r ScriptRunner, keyPrefix string, reserveTTL time.Duration, m *metrics.Metrics) *Gate {
	if r == nil {
		return nil
	}
	return &Gate{r: r, keyPrefix: keyPrefix, reserveTTL: reserveTTL, m: m}
}

// Lua 返回码
const (
	codeAcquired = 0  // 占用成功
	codeNoStock  = -1 // 明确库存不足
	codeNotWarm  = -2 // avail key 不存在，未预热
)

// acquireScript 原子判定并扣减，同时把占用记到本单的 reserve hash。
// ARGV: 1=数量 2=product_id 3=reserve TTL（秒）
const acquireScript = `
local avail = redis.call('GET', KEYS[1])
if not avail then
  return -2
end
if tonumber(avail) < tonumber(ARGV[1]) then
  return -1
end
redis.call('DECRBY', KEYS[1], ARGV[1])
redis.call('HSET', KEYS[2], ARGV[2], ARGV[1])
redis.call('EXPIRE', KEYS[2], ARGV[3])
return 0
`

// releaseScript 以 reserve hash 为准回滚：没有记录说明已释放过，天然幂等。
// 返回 -1 表示 avail key 已不存在（只删了 reserve，等待对账把可用量写回）。
// ARGV: 1=product_id
const releaseScript = `
local qty = redis.call('HGET', KEYS[1], ARGV[1])
if not qty then
  return 0
end
redis.call('HDEL', KEYS[1], ARGV[1])
if redis.call('EXISTS', KEYS[2]) == 1 then
  redis.call('INCRBY', KEYS[2], tonumber(qty))
  return tonumber(qty)
end
return -1
`

// Acquire 逐项占用令牌。
//
// 返回 ok=false 表示确定库存不足，调用方应直接返回 40004；
// 返回 err!=nil 表示闸门不可用，调用方应记录 WARN 并继续（fail-open）；
// 两种情况都已把本次已占用的令牌回滚。
func (g *Gate) Acquire(ctx context.Context, orderNo string, items []Item) (bool, error) {
	if g == nil || len(items) == 0 {
		return true, nil
	}

	acquired := make([]Item, 0, len(items))
	for _, item := range items {
		code, err := g.acquireOne(ctx, orderNo, item)
		if err != nil {
			g.m.GateError("acquire")
			g.m.GateDecision("acquire", "fail_open")
			g.rollback(ctx, orderNo, acquired)
			return true, err
		}

		switch code {
		case codeAcquired:
			g.m.GateDecision("acquire", "allow")
			acquired = append(acquired, item)
		case codeNoStock:
			g.m.GateDecision("acquire", "reject")
			g.rollback(ctx, orderNo, acquired)
			return false, nil
		case codeNotWarm:
			// 未预热：跳过该商品的闸门，交给 MySQL 裁决
			g.m.GateDecision("acquire", "skip_unwarmed")
		default:
			g.m.GateError("acquire")
			g.m.GateDecision("acquire", "fail_open")
			g.rollback(ctx, orderNo, acquired)
			return true, fmt.Errorf("stock: acquire 未知返回码 %d", code)
		}
	}
	return true, nil
}

// Release 释放某笔订单占用的令牌，幂等：重复调用第二次返回 0。
func (g *Gate) Release(ctx context.Context, orderNo string, items []Item) error {
	if g == nil || len(items) == 0 {
		return nil
	}

	var firstErr error
	for _, item := range items {
		code, err := g.releaseOne(ctx, orderNo, item)
		if err != nil {
			g.m.GateError("release")
			g.m.GateDecision("release", "error")
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		switch {
		case code > 0:
			g.m.GateDecision("release", "released")
		case code == 0:
			// 没有记录 = 已释放过，幂等命中
			g.m.GateDecision("release", "no_token")
		default:
			// avail key 丢了：不凭空加库存，等对账按 MySQL 值写回
			g.m.GateDecision("release", "avail_missing")
			logger.L().Warn("释放库存令牌时 avail key 缺失，等待对账收敛",
				zap.String("order_no", orderNo), zap.Uint64("product_id", item.ProductID))
		}
	}
	return firstErr
}

// Sync 用 MySQL 的权威值覆盖 Redis 可用量（写路径与对账共用）。
func (g *Gate) Sync(ctx context.Context, productID uint64, stock int64) error {
	if g == nil {
		return nil
	}
	const script = `return redis.call('SET', KEYS[1], ARGV[1])`
	err := g.r.Eval(ctx, script, []string{g.availKey(productID)}, stock).Err()
	if err != nil {
		g.m.GateError("sync")
	}
	return err
}

// Drop 删除商品的可售量 key（下架 / 删除时调用）。
func (g *Gate) Drop(ctx context.Context, productID uint64) error {
	if g == nil {
		return nil
	}
	const script = `return redis.call('DEL', KEYS[1])`
	err := g.r.Eval(ctx, script, []string{g.availKey(productID)}).Err()
	if err != nil {
		g.m.GateError("drop")
	}
	return err
}

// Avail 读取单个商品在 Redis 中的可用量，found=false 表示未预热。
func (g *Gate) Avail(ctx context.Context, productID uint64) (int64, bool, error) {
	if g == nil {
		return 0, false, nil
	}
	const script = `return redis.call('GET', KEYS[1])`
	value, err := g.r.Eval(ctx, script, []string{g.availKey(productID)}).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return value, true, nil
}

// MGetAvail 批量读取，供对账任务一次拿一页，避免 N 次往返。
// 返回的 map 不包含未预热的商品。
func (g *Gate) MGetAvail(ctx context.Context, productIDs []uint64) (map[uint64]int64, error) {
	result := make(map[uint64]int64, len(productIDs))
	if g == nil || len(productIDs) == 0 {
		return result, nil
	}

	keys := make([]string, len(productIDs))
	for i, id := range productIDs {
		keys[i] = g.availKey(id)
	}

	const script = `return redis.call('MGET', unpack(KEYS))`
	values, err := g.r.Eval(ctx, script, keys).Slice()
	if err != nil {
		return nil, err
	}

	for i, value := range values {
		if i >= len(productIDs) || value == nil {
			continue
		}
		switch v := value.(type) {
		case int64:
			result[productIDs[i]] = v
		case string:
			n, parseErr := strconv.ParseInt(v, 10, 64)
			if parseErr == nil {
				result[productIDs[i]] = n
			}
		}
	}
	return result, nil
}

func (g *Gate) acquireOne(ctx context.Context, orderNo string, item Item) (int, error) {
	code, err := g.r.Eval(ctx, acquireScript,
		[]string{g.availKey(item.ProductID), g.reserveKey(orderNo)},
		item.Quantity, item.ProductID, int64(g.reserveTTL.Seconds()),
	).Int()
	return int(code), err
}

func (g *Gate) releaseOne(ctx context.Context, orderNo string, item Item) (int, error) {
	code, err := g.r.Eval(ctx, releaseScript,
		[]string{g.reserveKey(orderNo), g.availKey(item.ProductID)},
		item.ProductID,
	).Int()
	return int(code), err
}

// rollback 失败只打 WARN：令牌有 TTL，且对账会按 MySQL 值收敛，不会长期泄漏。
func (g *Gate) rollback(ctx context.Context, orderNo string, items []Item) {
	if len(items) == 0 {
		return
	}
	// 用 WithoutCancel：请求被取消时补偿仍要执行
	if err := g.Release(context.WithoutCancel(ctx), orderNo, items); err != nil {
		logger.L().Warn("回滚库存令牌失败，依赖 TTL 与对账兜底",
			zap.String("order_no", orderNo), zap.Error(err))
	}
}

func (g *Gate) availKey(productID uint64) string {
	return g.keyPrefix + ":stock:avail:" + strconv.FormatUint(productID, 10)
}

func (g *Gate) reserveKey(orderNo string) string {
	return g.keyPrefix + ":stock:reserve:" + orderNo
}
