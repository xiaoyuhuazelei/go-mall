package cache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	mrand "math/rand"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

// nullMarker 空值标记：商品不存在时写入，防止缓存穿透反复打库。
const nullMarker = "__NULL__"

// 熔断默认值：配置未提供时兜底。
const (
	defaultBreakerThreshold = 3
	defaultBreakerCooldown  = 30 * time.Second
)

// defaultJitterRatio 抖动上限 = 逻辑 TTL 的 1/5；配置为 0 表示不抖动。
// 如果抖动是固定 0~15s，小 TTL（比如 5s）实际过期时间会漂到 5~20s，调参时非常迷惑。
const defaultJitterRatio = 5

// defaultStaleRetention 逻辑过期后 key 的物理保留时间兜底值。
const defaultStaleRetention = 5 * time.Minute

// defaultListTTL 列表缓存兜底 TTL：列表比详情更容易变化，TTL 更短。
const defaultListTTL = 30 * time.Second

// ErrCircuitOpen 表示熔断器已打开，本次调用直接跳过缓存。
var ErrCircuitOpen = errors.New("cache: 熔断中，跳过缓存")

// envelope 逻辑过期信封：
// key 的物理 TTL 设得比逻辑 TTL 长，是否过期由 ExpireAt 判断，
// 过期后由调用方返回旧值并异步刷新，避免请求阻塞。
type envelope struct {
	ExpireAt int64           `json:"expire_at"` // UnixNano
	Data     json.RawMessage `json:"data"`
}

// Config Redis 连接与缓存策略。
type Config struct {
	Host        string
	Port        int
	Password    string
	DB          int
	PoolSize    int
	DialTimeout time.Duration
	KeyPrefix   string
	ProductTTL  time.Duration
	NullTTL     time.Duration
	LockTTL     time.Duration
	// JitterRatio 逻辑 TTL 的抖动上限 = TTL / JitterRatio，0 表示不抖动
	JitterRatio int

	// StaleRetention 逻辑过期后 key 的物理保留时间，用于兜底回收
	StaleRetention time.Duration
	// ListTTL 商品列表缓存 TTL
	ListTTL time.Duration
	// 熔断：连续失败达到 BreakerThreshold 后短路 BreakerCooldown
	BreakerThreshold int
	BreakerCooldown  time.Duration
}

// Client 对 redis.Client 的薄封装：统一 key 前缀、JSON 编解码、分布式锁与熔断。
type Client struct {
	rdb         *redis.Client
	keyPrefix   string
	productTTL  time.Duration
	nullTTL     time.Duration
	lockTTL     time.Duration
	retention   time.Duration
	jitterRatio int
	listTTL     time.Duration

	breakerThreshold int
	breakerCooldown  time.Duration

	failures  atomic.Int32 // 连续失败次数
	openUntil atomic.Int64 // 熔断截止时间（UnixNano），0 表示关闭
	probing   atomic.Bool  // 半开状态下是否已有请求在探测
}

// New 建立连接并做一次 PING 探测。
func New(cfg Config) (*Client, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:         fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Password:     cfg.Password,
		DB:           cfg.DB,
		PoolSize:     cfg.PoolSize,
		DialTimeout:  cfg.DialTimeout,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
	})

	ctx, cancel := context.WithTimeout(context.Background(), cfg.DialTimeout)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("cache: 连接 Redis 失败: %w", err)
	}

	threshold := cfg.BreakerThreshold
	if threshold <= 0 {
		threshold = defaultBreakerThreshold
	}
	cooldown := cfg.BreakerCooldown
	if cooldown <= 0 {
		cooldown = defaultBreakerCooldown
	}
	retention := cfg.StaleRetention
	if retention <= 0 {
		retention = defaultStaleRetention
	}
	jitter := cfg.JitterRatio
	if jitter < 0 {
		jitter = defaultJitterRatio
	}
	listTTL := cfg.ListTTL
	if listTTL <= 0 {
		listTTL = defaultListTTL
	}

	return &Client{
		rdb:              rdb,
		keyPrefix:        cfg.KeyPrefix,
		productTTL:       cfg.ProductTTL,
		nullTTL:          cfg.NullTTL,
		lockTTL:          cfg.LockTTL,
		retention:        retention,
		jitterRatio:      jitter,
		listTTL:          listTTL,
		breakerThreshold: threshold,
		breakerCooldown:  cooldown,
	}, nil
}

func (c *Client) Close() error {
	return c.rdb.Close()
}

func (c *Client) Ping(ctx context.Context) error {
	return c.rdb.Ping(ctx).Err()
}

// checkOpen 熔断器：
//
//	关闭   → 放行
//	打开   → 返回 ErrCircuitOpen
//	半开   → 只放行一个探测请求，其余继续跳过缓存
func (c *Client) checkOpen() error {
	until := c.openUntil.Load()
	if until == 0 {
		return nil
	}
	if time.Now().UnixNano() < until {
		return ErrCircuitOpen
	}

	// 冷却结束：用 CAS 抢占探测权，抢不到的直接跳过缓存，
	// 避免冷却到点的瞬间一批请求同时打到 Redis 上。
	if c.probing.CompareAndSwap(false, true) {
		return nil
	}
	return ErrCircuitOpen
}

// record 记录调用结果：成功即恢复，失败达到阈值即打开熔断。
func (c *Client) record(err error) {
	if err == nil {
		c.failures.Store(0)
		c.openUntil.Store(0)
		c.probing.Store(false)
		return
	}

	if c.openUntil.Load() != 0 {
		// 半开状态的探测也失败：立刻重新熔断，不必再等累计 3 次
		c.openUntil.Store(time.Now().Add(c.breakerCooldown).UnixNano())
		c.probing.Store(false)
		return
	}

	if c.failures.Add(1) >= int32(c.breakerThreshold) {
		c.openUntil.Store(time.Now().Add(c.breakerCooldown).UnixNano())
		c.failures.Store(0)
	}
}

// ProductKey 商品详情缓存 key。
func (c *Client) ProductKey(id uint64) string {
	return fmt.Sprintf("%s:product:detail:%d", c.keyPrefix, id)
}

// ProductListKey 商品列表缓存 key：版本号 + 查询条件哈希。
// 版本号由写操作递增，递增后所有旧列表 key 立即失效，并随时间自然回收。
func (c *Client) ProductListKey(version int64, params string) string {
	sum := fnv.New64a()
	_, _ = sum.Write([]byte(params))
	return fmt.Sprintf("%s:product:list:%d:%x", c.keyPrefix, version, sum.Sum64())
}

// ListTTL 列表缓存 TTL。
func (c *Client) ListTTL() time.Duration {
	return c.listTTL
}

// SetJSON 写入普通 JSON 缓存（无逻辑过期），TTL 自动叠加抖动。
func (c *Client) SetJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = c.listTTL
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("cache: 序列化失败: %w", err)
	}
	if err := c.checkOpen(); err != nil {
		return err
	}
	err = c.rdb.Set(ctx, key, payload, ttl+c.jitterFor(ttl)).Err()
	c.record(err)
	return err
}

// Version 读取版本号，key 不存在时返回 0。
func (c *Client) Version(ctx context.Context, name string) (int64, error) {
	if err := c.checkOpen(); err != nil {
		return 0, err
	}
	value, err := c.rdb.Get(ctx, c.versionKey(name)).Int64()
	if errors.Is(err, redis.Nil) {
		c.record(nil)
		return 0, nil
	}
	c.record(err)
	return value, err
}

// BumpVersion 递增版本号，让该维度下所有旧缓存 key 失效。
func (c *Client) BumpVersion(ctx context.Context, name string) error {
	if err := c.checkOpen(); err != nil {
		return err
	}
	err := c.rdb.Incr(ctx, c.versionKey(name)).Err()
	c.record(err)
	return err
}

func (c *Client) versionKey(name string) string {
	return fmt.Sprintf("%s:ver:%s", c.keyPrefix, name)
}

// LockKey 分布式锁 key，挂在业务 key 下面便于排查。
func (c *Client) LockKey(key string) string {
	return key + ":lock"
}

func (c *Client) LockTTL() time.Duration {
	return c.lockTTL
}

// jitter 返回商品缓存本次写入的随机抖动，避免大批 key 同时失效。
// jitter_ratio <= 0 时不抖动，过期时间精确可控（演示 / 压测用）。
func (c *Client) jitter() time.Duration {
	return c.jitterFor(c.productTTL)
}

// jitterFor 按比例给任意 TTL 加抖动：0 表示不抖动。
func (c *Client) jitterFor(base time.Duration) time.Duration {
	max := c.jitterMaxFor(base)
	if max <= 0 {
		return 0
	}
	return time.Duration(mrand.Int63n(int64(max)))
}

// jitterMax 商品缓存抖动上限，0 表示不抖动。
func (c *Client) jitterMax() time.Duration {
	return c.jitterMaxFor(c.productTTL)
}

func (c *Client) jitterMaxFor(base time.Duration) time.Duration {
	if c.jitterRatio <= 0 {
		return 0
	}
	return base / time.Duration(c.jitterRatio)
}

// Settings 暴露生效的缓存参数，供启动日志打印，便于确认配置是否真的生效。
type Settings struct {
	Addr             string
	KeyPrefix        string
	ProductTTL       time.Duration
	JitterMax        time.Duration
	JitterRatio      int
	NullTTL          time.Duration
	LockTTL          time.Duration
	StaleRetention   time.Duration
	ListTTL          time.Duration
	BreakerThreshold int
	BreakerCooldown  time.Duration
}

func (c *Client) Settings() Settings {
	return Settings{
		Addr:             c.rdb.Options().Addr,
		KeyPrefix:        c.keyPrefix,
		ProductTTL:       c.productTTL,
		JitterMax:        c.jitterMax(),
		JitterRatio:      c.jitterRatio,
		NullTTL:          c.nullTTL,
		LockTTL:          c.lockTTL,
		StaleRetention:   c.retention,
		ListTTL:          c.listTTL,
		BreakerThreshold: c.breakerThreshold,
		BreakerCooldown:  c.breakerCooldown,
	}
}

// GetJSON 读取并反序列化。
// found 表示 key 存在；isNull 表示命中空值标记；stale 表示逻辑已过期（数据仍可用）。
func (c *Client) GetJSON(ctx context.Context, key string, dest any) (found, isNull, stale bool, err error) {
	if err = c.checkOpen(); err != nil {
		return false, false, false, err
	}
	found, isNull, stale, err = c.getJSON(ctx, key, dest)
	c.record(err)
	return found, isNull, stale, err
}

func (c *Client) getJSON(ctx context.Context, key string, dest any) (found, isNull, stale bool, err error) {
	raw, err := c.rdb.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return false, false, false, nil
	}
	if err != nil {
		return false, false, false, err
	}
	if raw == nullMarker {
		return true, true, false, nil
	}

	var env envelope
	if err := json.Unmarshal([]byte(raw), &env); err == nil && env.ExpireAt != 0 && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, dest); err != nil {
			return false, false, false, fmt.Errorf("cache: 反序列化失败: %w", err)
		}
		return true, false, time.Now().UnixNano() > env.ExpireAt, nil
	}

	// 兼容旧格式（没有信封的裸 JSON）：按逻辑过期处理，下次读会异步升级成新格式
	if err := json.Unmarshal([]byte(raw), dest); err != nil {
		return false, false, false, fmt.Errorf("cache: 反序列化失败: %w", err)
	}
	return true, false, true, nil
}

// SetProduct 写入商品缓存：
// 数据外面包一层信封，记录逻辑过期时间；物理 TTL 留 3 倍兜底，
// 即使长时间没有请求触发刷新，key 最终也会被 Redis 回收。
func (c *Client) SetProduct(ctx context.Context, key string, value any) error {
	// 先序列化再探测熔断：序列化失败不该占用半开阶段的探测权
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("cache: 序列化失败: %w", err)
	}
	if err := c.checkOpen(); err != nil {
		return err
	}

	ttl := c.productTTL + c.jitter()
	payload, err := json.Marshal(envelope{
		ExpireAt: time.Now().Add(ttl).UnixNano(),
		Data:     data,
	})
	if err != nil {
		return fmt.Errorf("cache: 序列化失败: %w", err)
	}

	err = c.rdb.Set(ctx, key, payload, c.physicalTTL(ttl)).Err()
	c.record(err)
	return err
}

// physicalTTL 物理保留时间：至少是逻辑 TTL 的 3 倍，且不小于 stale_retention。
// 逻辑过期后 key 还要能撑一段时间，让请求可以「先返回旧值、再异步刷新」；
// 但最终必须被回收，避免长期无访问的 key 永久占用内存。
func (c *Client) physicalTTL(logicalTTL time.Duration) time.Duration {
	physical := logicalTTL * 3
	if physical < c.retention {
		physical = c.retention
	}
	return physical
}

// SetNull 写入空值标记。
// TTL 比正常缓存短（避免商品创建后长时间返回 404），同样加抖动，
// 防止大量「不存在的 ID」在同一时刻集体过期、瞬间回源。
func (c *Client) SetNull(ctx context.Context, key string) error {
	if err := c.checkOpen(); err != nil {
		return err
	}
	ttl := c.nullTTL + c.jitterFor(c.nullTTL)
	err := c.rdb.Set(ctx, key, nullMarker, ttl).Err()
	c.record(err)
	return err
}

// Delete 删除缓存（写操作后调用，而不是更新缓存）。
func (c *Client) Delete(ctx context.Context, key string) error {
	return c.DeleteMany(ctx, []string{key})
}

// DeleteMany 用 pipeline 批量删除，减少往返次数。
func (c *Client) DeleteMany(ctx context.Context, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	if err := c.checkOpen(); err != nil {
		return err
	}
	pipe := c.rdb.Pipeline()
	for _, key := range keys {
		pipe.Del(ctx, key)
	}
	_, err := pipe.Exec(ctx)
	c.record(err)
	return err
}

// unlockScript 只有 value 匹配才删除，避免释放掉别人（锁已超时后被抢占）的锁。
var unlockScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
end
return 0
`)

// TryLock 尝试获取分布式锁：SET key token NX PX ttl。
func (c *Client) TryLock(ctx context.Context, key, token string) (bool, error) {
	if err := c.checkOpen(); err != nil {
		return false, err
	}
	ok, err := c.rdb.SetNX(ctx, key, token, c.lockTTL).Result()
	c.record(err)
	return ok, err
}

// Unlock 释放锁，先比对 token 再删除。
func (c *Client) Unlock(ctx context.Context, key, token string) error {
	if err := c.checkOpen(); err != nil {
		return err
	}
	err := unlockScript.Run(ctx, c.rdb, []string{key}, token).Err()
	c.record(err)
	return err
}

// NewLockToken 生成锁标识。
func NewLockToken() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf[:])
}

// Eval 执行 Lua 脚本，供库存闸门复用缓存连接池。
//
// 刻意不走熔断器：闸门由调用方做 fail-open，不能因为缓存熔断把下单直接拒掉；
// 闸门失败的最坏结果只是多打几次数据库。
func (c *Client) Eval(ctx context.Context, script string, keys []string, args ...any) *redis.Cmd {
	return c.rdb.Eval(ctx, script, keys, args...)
}
