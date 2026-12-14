// Package idem 提供「客户端幂等键」的 Redis 去重层。
//
// 定位与库存闸门一致：Redis 只做快速去重，MySQL 的 uk_user_idem 唯一索引才是权威。
//   - 抢锁失败（Redis 挂了）：直接放行去下单，靠唯一索引兜底，不会重复建单；
//   - 记录丢失（过期/清库）：同 key 的并发请求会在 DB 层撞 1062，回查已有订单返回。
//
// 值格式：
//
//	P:<token>     处理中，token 是这一次请求独有的随机串
//	D:<order_no>  已完成
//
// 用 token 而不是固定占位符，是为了让「释放锁」「回填结果」只对自己那次请求生效；
// 否则并发时会把别人的锁当成自己的，既能绕过互斥，也能误删别人的进度。
package idem

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// ScriptRunner 只暴露 EVAL：复用 cache.Client 的连接池与熔断旁路语义。
type ScriptRunner interface {
	Eval(ctx context.Context, script string, keys []string, args ...any) *redis.Cmd
}

// 状态码，与 Lua 返回值一一对应。
const (
	StateAcquired = 0 // 抢到锁，由本次请求负责下单
	StateDone     = 1 // 已经下过单，orderNo 是之前成功的订单号
	StateInFlight = 2 // 另一个同 key 请求正在处理
)

const (
	processingPrefix = "P:"
	donePrefix       = "D:"
)

// beginScript 抢锁；抢不到时把当前值与状态带回来。
// ARGV: 1=本次 token 2=锁 TTL（秒）
const beginScript = `
local ok = redis.call('SET', KEYS[1], ARGV[1], 'NX', 'EX', ARGV[2])
if ok then
  return {0, ''}
end
local cur = redis.call('GET', KEYS[1])
if not cur then
  return {0, ''}
end
if string.sub(cur, 1, 2) == 'P:' then
  return {2, ''}
end
return {1, string.sub(cur, 3)}
`

// completeScript 只把自己的占位符换成订单号，不碰别人的值。
// ARGV: 1=本次 token 2=订单号 3=结果 TTL（秒）
const completeScript = `
if redis.call('GET', KEYS[1]) == ARGV[1] then
  return redis.call('SET', KEYS[1], ARGV[2], 'EX', ARGV[3])
end
return 0
`

// abortScript 只删自己的占位符，失败时允许客户端重试。
// ARGV: 1=本次 token
const abortScript = `
if redis.call('GET', KEYS[1]) == ARGV[1] then
  return redis.call('DEL', KEYS[1])
end
return 0
`

// Store 幂等键的去重存储；nil 表示未启用（Redis 不可用）。
type Store struct {
	r         ScriptRunner
	keyPrefix string
	ttl       time.Duration // 结果保留时间（去重窗口）
	lockTTL   time.Duration // 处理中占位的有效期，防进程崩溃后永久卡住
}

// New 构造 Store。r 为 nil 时返回 nil，调用方按「未启用」处理。
func New(r ScriptRunner, keyPrefix string, ttl, lockTTL time.Duration) *Store {
	if r == nil {
		return nil
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	if lockTTL <= 0 {
		lockTTL = time.Minute
	}
	return &Store{r: r, keyPrefix: keyPrefix, ttl: ttl, lockTTL: lockTTL}
}

// Begin 尝试为 (userID, key) 抢锁。
//
// 返回的 token 只在 state=StateAcquired 时有意义，后续 Complete/Abort 必须带上它；
// state=StateDone 时 orderNo 是之前下单成功的订单号。
func (s *Store) Begin(ctx context.Context, userID uint64, key string) (state int, token, orderNo string, err error) {
	if s == nil {
		return StateAcquired, "", "", nil
	}
	token = processingPrefix + randomToken()

	raw, err := s.r.Eval(ctx, beginScript,
		[]string{s.key(userID, key)},
		token, int64(s.lockTTL.Seconds()),
	).Slice()
	if err != nil {
		return StateAcquired, "", "", err
	}
	if len(raw) > 0 {
		if code, ok := raw[0].(int64); ok {
			state = int(code)
		}
	}
	if len(raw) > 1 {
		if value, ok := raw[1].(string); ok {
			orderNo = value
		}
	}
	return state, token, orderNo, nil
}

// Complete 把占位符替换成订单号，开启去重窗口。
func (s *Store) Complete(ctx context.Context, userID uint64, key, token, orderNo string) error {
	if s == nil {
		return nil
	}
	if token == "" {
		return nil
	}
	return s.r.Eval(ctx, completeScript,
		[]string{s.key(userID, key)},
		token, donePrefix+orderNo, int64(s.ttl.Seconds()),
	).Err()
}

// Remember 无条件记录「这个 key 已经对应某笔订单」。
//
// 用在「唯一索引冲突后回查成功」的场景：此时本请求并没有持有 token，
// 但有义务把结果补上，否则下一次同 key 请求会重新走下单流程。
func (s *Store) Remember(ctx context.Context, userID uint64, key, orderNo string) error {
	if s == nil {
		return nil
	}
	return s.r.Eval(ctx, `
return redis.call('SET', KEYS[1], ARGV[1], 'EX', ARGV[2])
`, []string{s.key(userID, key)}, donePrefix+orderNo, int64(s.ttl.Seconds())).Err()
}

// Abort 下单失败时释放占位符，让客户端可以立刻重试。
func (s *Store) Abort(ctx context.Context, userID uint64, key, token string) error {
	if s == nil || token == "" {
		return nil
	}
	return s.r.Eval(ctx, abortScript,
		[]string{s.key(userID, key)},
		token,
	).Err()
}

// Forget 无条件删除记录：用于「Redis 说已完成，但库里查不到订单」的脏数据，
// 让客户端能重新走一次下单，而不是一直拿到一个不存在的订单号。
func (s *Store) Forget(ctx context.Context, userID uint64, key string) error {
	if s == nil {
		return nil
	}
	return s.r.Eval(ctx, `return redis.call('DEL', KEYS[1])`, []string{s.key(userID, key)}).Err()
}

func (s *Store) key(userID uint64, key string) string {
	return s.keyPrefix + ":idem:order:" + strconv.FormatUint(userID, 10) + ":" + key
}

// randomToken 生成一次请求独有的锁标识（8 字节随机 → 16 位十六进制）。
func randomToken() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		// 极端情况下退化成时间戳，只影响唯一性强度，不影响正确性
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buf)
}
