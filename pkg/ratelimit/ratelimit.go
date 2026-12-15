// Package ratelimit 基于 Redis 的令牌桶，用于保护登录、下单等写接口。
//
// 和闸门一样是「可降级」组件：Redis 不可用时调用方 fail-open（放行 + WARN），
// 限流失效最多是被刷一阵，不能因为限流把正常请求全部拒掉。
package ratelimit

import (
	"context"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// ScriptRunner 只暴露 EVAL，复用 cache.Client 的连接池。
type ScriptRunner interface {
	Eval(ctx context.Context, script string, keys []string, args ...any) *redis.Cmd
}

// Rule 令牌桶参数：Rate 每秒补充的令牌数，Burst 桶容量（允许的瞬时并发）。
type Rule struct {
	Rate  float64 `mapstructure:"rate"`
	Burst int     `mapstructure:"burst"`
}

// Enabled 未配置（或显式配 0）视为不启用。
func (r Rule) Enabled() bool {
	return r.Rate > 0 && r.Burst > 0
}

// bucketScript 原子地「按时间补充 → 扣 1 个令牌 → 回写」。
// ARGV: 1=rate 2=burst 3=now(ms)
// 返回: {是否放行, 剩余令牌}
const bucketScript = `
local rate = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])
local now = tonumber(ARGV[3])

local data = redis.call('HMGET', KEYS[1], 'tokens', 'ts')
local tokens = tonumber(data[1])
local ts = tonumber(data[2])
if not tokens or not ts then
  tokens = burst
  ts = now
end

local delta = (now - ts) / 1000.0
if delta < 0 then
  delta = 0
end
tokens = math.min(burst, tokens + delta * rate)

local allowed = 0
if tokens >= 1 then
  tokens = tokens - 1
  allowed = 1
end

redis.call('HSET', KEYS[1], 'tokens', tostring(tokens), 'ts', tostring(now))
redis.call('EXPIRE', KEYS[1], math.ceil(burst / rate) + 1)
return {allowed, math.floor(tokens)}
`

// Limiter 限流器；nil 表示未启用。
type Limiter struct {
	r         ScriptRunner
	keyPrefix string
	now       func() time.Time
}

// New 构造限流器。r 为 nil 时返回 nil。
func New(r ScriptRunner, keyPrefix string) *Limiter {
	if r == nil {
		return nil
	}
	return &Limiter{r: r, keyPrefix: keyPrefix, now: time.Now}
}

// Allow 判断 key 是否放行，同时返回剩余令牌数（用于响应头）。
func (l *Limiter) Allow(ctx context.Context, key string, rule Rule) (bool, int, error) {
	if l == nil || !rule.Enabled() {
		return true, 0, nil
	}

	raw, err := l.r.Eval(ctx, bucketScript,
		[]string{l.keyPrefix + ":rl:" + key},
		rule.Rate, rule.Burst, l.now().UnixMilli(),
	).Slice()
	if err != nil {
		return true, 0, err
	}

	allowed := true
	remaining := 0
	if len(raw) > 0 {
		if code, ok := raw[0].(int64); ok {
			allowed = code == 1
		}
	}
	if len(raw) > 1 {
		if left, ok := raw[1].(int64); ok {
			remaining = int(left)
		}
	}
	return allowed, remaining, nil
}

// KeyIP 登录等未登录接口按客户端 IP 限流。
func KeyIP(scope, ip string) string {
	return scope + ":ip:" + ip
}

// KeyUser 已登录接口按用户限流。
func KeyUser(scope string, userID uint64) string {
	return scope + ":user:" + strconv.FormatUint(userID, 10)
}
