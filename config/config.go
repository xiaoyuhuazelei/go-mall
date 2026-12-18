package config

import (
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config 汇总应用全部配置，按模块分组，避免业务代码里到处读环境变量。
type Config struct {
	App       AppConfig       `mapstructure:"app"`
	Server    ServerConfig    `mapstructure:"server"`
	Metrics   MetricsConfig   `mapstructure:"metrics"`
	RateLimit RateLimitConfig `mapstructure:"ratelimit"`
	Payment   PaymentConfig   `mapstructure:"payment"`
	Log       LogConfig       `mapstructure:"log"`
	MySQL     MySQLConfig     `mapstructure:"mysql"`
	Redis     RedisConfig     `mapstructure:"redis"`
	Order     OrderConfig     `mapstructure:"order"`
	MQ        MQConfig        `mapstructure:"mq"`
	Stock     StockConfig     `mapstructure:"stock"`
	JWT       JWTConfig       `mapstructure:"jwt"`
}

// RateLimitConfig 接口限流：登录/注册按 IP，下单按用户。
type RateLimitConfig struct {
	Enabled bool `mapstructure:"enabled"`
	// LoginRate / LoginBurst 登录接口令牌桶：每秒补充速率 / 桶容量
	LoginRate  float64 `mapstructure:"login_rate"`
	LoginBurst int     `mapstructure:"login_burst"`
	// RegisterRate / RegisterBurst 注册接口令牌桶（按 IP）
	RegisterRate  float64 `mapstructure:"register_rate"`
	RegisterBurst int     `mapstructure:"register_burst"`
	// OrderRate / OrderBurst 下单接口令牌桶
	OrderRate  float64 `mapstructure:"order_rate"`
	OrderBurst int     `mapstructure:"order_burst"`
}

// PaymentConfig 支付网关回调（模拟网关）。
type PaymentConfig struct {
	Enabled bool `mapstructure:"enabled"`
	// MockPayEnabled 是否注册「模拟支付」接口 POST /orders/:id/pay。
	// 该接口不经过真实支付网关，只用于本地演示；生产环境必须关闭。
	MockPayEnabled bool `mapstructure:"mock_pay_enabled"`
	// CallbackSecret 校验回调签名用的密钥，生产环境必须覆盖为网关分配的值
	CallbackSecret string `mapstructure:"callback_secret"`
	// MaxSkew 回调时间戳与服务器时间的最大允许偏差，防重放
	MaxSkew time.Duration `mapstructure:"max_skew"`
}

type AppConfig struct {
	Name string `mapstructure:"name"`
	Env  string `mapstructure:"env"`
}

type ServerConfig struct {
	Addr              string        `mapstructure:"addr"`
	Mode              string        `mapstructure:"mode"`
	ReadTimeout       time.Duration `mapstructure:"read_timeout"`
	ReadHeaderTimeout time.Duration `mapstructure:"read_header_timeout"`
	WriteTimeout      time.Duration `mapstructure:"write_timeout"`
	IdleTimeout       time.Duration `mapstructure:"idle_timeout"`
	ShutdownTimeout   time.Duration `mapstructure:"shutdown_timeout"`
	// TrustedProxies 允许注入 X-Forwarded-For / X-Real-IP 的代理 IP 或 CIDR。
	// 默认只信任本机回环；容器部署时必须显式设置为网关地址/网段。
	TrustedProxies []string `mapstructure:"trusted_proxies"`
}

// MetricsConfig Prometheus 指标暴露。
// 关闭后 /metrics 不注册，所有埋点退化为空操作。
type MetricsConfig struct {
	Enabled bool   `mapstructure:"enabled"`
	Path    string `mapstructure:"path"`
}

type LogConfig struct {
	Level      string `mapstructure:"level"`
	Filename   string `mapstructure:"filename"`
	MaxSize    int    `mapstructure:"max_size"`
	MaxAge     int    `mapstructure:"max_age"`
	MaxBackups int    `mapstructure:"max_backups"`
	Compress   bool   `mapstructure:"compress"`
	Console    bool   `mapstructure:"console"`
}

type MySQLConfig struct {
	Host            string        `mapstructure:"host"`
	Port            int           `mapstructure:"port"`
	User            string        `mapstructure:"user"`
	Password        string        `mapstructure:"password"`
	Database        string        `mapstructure:"database"`
	Charset         string        `mapstructure:"charset"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	MaxOpenConns    int           `mapstructure:"max_open_conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
	LogLevel        string        `mapstructure:"log_level"`
}

// RedisConfig 缓存连接与策略。
type RedisConfig struct {
	Host        string        `mapstructure:"host"`
	Port        int           `mapstructure:"port"`
	Password    string        `mapstructure:"password"`
	DB          int           `mapstructure:"db"`
	PoolSize    int           `mapstructure:"pool_size"`
	DialTimeout time.Duration `mapstructure:"dial_timeout"`
	KeyPrefix   string        `mapstructure:"key_prefix"`
	ProductTTL  time.Duration `mapstructure:"product_ttl"`
	NullTTL     time.Duration `mapstructure:"null_ttl"`
	LockTTL     time.Duration `mapstructure:"lock_ttl"`
	// StaleRetention 逻辑过期后 key 的物理保留时间，用于兜底回收
	StaleRetention time.Duration `mapstructure:"stale_retention"`
	// ListTTL 商品列表缓存 TTL
	ListTTL time.Duration `mapstructure:"list_ttl"`
	// JitterRatio 逻辑 TTL 的抖动上限 = TTL / JitterRatio，0 表示不抖动
	JitterRatio int `mapstructure:"jitter_ratio"`
	// 熔断：连续失败达到 BreakerThreshold 后跳过缓存 BreakerCooldown
	BreakerThreshold int           `mapstructure:"breaker_threshold"`
	BreakerCooldown  time.Duration `mapstructure:"breaker_cooldown"`
}

// OrderConfig 订单超时与扫描策略。
type OrderConfig struct {
	// Timeout 待支付订单超过该时长未支付，自动取消并释放锁定库存
	Timeout time.Duration `mapstructure:"timeout"`
	// ScanInterval 超时扫描间隔
	ScanInterval time.Duration `mapstructure:"scan_interval"`
	// ScanBatch 每轮最多扫描多少张订单
	ScanBatch int `mapstructure:"scan_batch"`
	// ScanIntervalDegraded MQ 投递失败（或未启用）时的兜底扫描频率
	ScanIntervalDegraded time.Duration `mapstructure:"scan_interval_degraded"`
	// IdempotencyTTL 幂等键结果的保留时间（去重窗口）
	IdempotencyTTL time.Duration `mapstructure:"idempotency_ttl"`
	// IdempotencyLockTTL 「处理中」占位的有效期，防止进程崩溃后同 key 永久卡住
	IdempotencyLockTTL time.Duration `mapstructure:"idempotency_lock_ttl"`
}

// MQConfig RocketMQ 延迟消息配置。
// MQ 只做加速：启动失败或投递失败都会降级为扫表，不影响下单。
type MQConfig struct {
	Enabled       bool   `mapstructure:"enabled"`
	NameServer    string `mapstructure:"name_server"`
	ProducerGroup string `mapstructure:"producer_group"`
	ConsumerGroup string `mapstructure:"consumer_group"`
	Topic         string `mapstructure:"topic"`
	// DelayLevel 0 表示按 order.timeout 自动映射到 18 个档位之一
	DelayLevel int `mapstructure:"delay_level"`
	// LogLevel RocketMQ SDK 自身日志级别；默认 warn，避免心跳日志刷屏
	LogLevel string `mapstructure:"log_level"`
}

// StockConfig 库存准入闸门与对账。
// 闸门只做削峰：Redis 异常或未预热时一律放行，由 MySQL 条件更新裁决。
type StockConfig struct {
	Enabled bool `mapstructure:"enabled"`
	// ReserveTTL 令牌保留时间；<=0 表示自动取 order.timeout + 10m
	ReserveTTL time.Duration `mapstructure:"reserve_ttl"`
	// ReconcileInterval 对账间隔
	ReconcileInterval time.Duration `mapstructure:"reconcile_interval"`
	// ReconcileBatch 每轮对账处理多少商品（按 id 游标轮转）
	ReconcileBatch int `mapstructure:"reconcile_batch"`
}

// ReserveTTLOrDefault 返回实际生效的令牌保留时间。
func (c StockConfig) ReserveTTLOrDefault(orderTimeout time.Duration) time.Duration {
	if c.ReserveTTL > 0 {
		return c.ReserveTTL
	}
	return orderTimeout + 10*time.Minute
}

// JWTConfig 登录签发与校验配置。
type JWTConfig struct {
	Secret string        `mapstructure:"secret"`
	Issuer string        `mapstructure:"issuer"`
	Expire time.Duration `mapstructure:"expire"`
}

// IsProd 用于区分生产环境的严格校验。
func (c *Config) IsProd() bool {
	return strings.EqualFold(c.App.Env, "prod")
}

// Load 读取 yaml 并映射为强类型配置，环境变量可覆盖（前缀 MALL_，如 MALL_MYSQL_PASSWORD）。
func Load(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetEnvPrefix("MALL")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	v.AllowEmptyEnv(true)
	setDefaults(v)

	// 显式绑定每个已知 key：viper 的 Unmarshal 只遍历 AllKeys，
	// 仅靠 AutomaticEnv 时容器里用 MALL_MYSQL_HOST 覆盖会不生效。
	for _, key := range v.AllKeys() {
		if err := v.BindEnv(key); err != nil {
			return nil, fmt.Errorf("bind env %s: %w", key, err)
		}
	}

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}

	cfg := new(Config)
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("app.name", "mall")
	v.SetDefault("app.env", "dev")
	v.SetDefault("server.addr", ":8080")
	v.SetDefault("server.mode", "release")
	v.SetDefault("server.read_timeout", "10s")
	v.SetDefault("server.read_header_timeout", "5s")
	v.SetDefault("server.write_timeout", "10s")
	v.SetDefault("server.idle_timeout", "60s")
	v.SetDefault("server.shutdown_timeout", "10s")
	v.SetDefault("server.trusted_proxies", []string{"127.0.0.1", "::1"})
	v.SetDefault("metrics.enabled", false)
	v.SetDefault("metrics.path", "/metrics")
	v.SetDefault("ratelimit.enabled", true)
	v.SetDefault("ratelimit.login_rate", 5)
	v.SetDefault("ratelimit.login_burst", 10)
	v.SetDefault("ratelimit.register_rate", 5)
	v.SetDefault("ratelimit.register_burst", 20)
	v.SetDefault("ratelimit.order_rate", 20)
	v.SetDefault("ratelimit.order_burst", 50)
	v.SetDefault("payment.enabled", true)
	// 只用于本地演示；生产环境启动校验会强制要求关闭。
	v.SetDefault("payment.mock_pay_enabled", true)
	v.SetDefault("payment.callback_secret", "mall-dev-pay-secret")
	v.SetDefault("payment.max_skew", "5m")
	v.SetDefault("log.level", "info")
	v.SetDefault("log.filename", "logs/app.log")
	v.SetDefault("log.max_size", 100)
	v.SetDefault("log.max_age", 7)
	v.SetDefault("log.max_backups", 10)
	v.SetDefault("log.compress", true)
	v.SetDefault("log.console", true)
	v.SetDefault("mysql.host", "127.0.0.1")
	v.SetDefault("mysql.port", 3306)
	v.SetDefault("mysql.user", "")
	v.SetDefault("mysql.password", "")
	v.SetDefault("mysql.database", "")
	v.SetDefault("mysql.charset", "utf8mb4")
	v.SetDefault("mysql.max_idle_conns", 10)
	v.SetDefault("mysql.max_open_conns", 100)
	v.SetDefault("mysql.conn_max_lifetime", "30m")
	v.SetDefault("mysql.log_level", "warn")
	v.SetDefault("redis.host", "127.0.0.1")
	v.SetDefault("redis.port", 6379)
	v.SetDefault("redis.password", "")
	v.SetDefault("redis.db", 0)
	v.SetDefault("redis.pool_size", 20)
	v.SetDefault("redis.dial_timeout", "3s")
	v.SetDefault("redis.key_prefix", "mall")
	v.SetDefault("redis.product_ttl", "60s")
	v.SetDefault("redis.null_ttl", "30s")
	v.SetDefault("redis.lock_ttl", "5s")
	v.SetDefault("redis.stale_retention", "5m")
	v.SetDefault("redis.jitter_ratio", 5)
	v.SetDefault("redis.list_ttl", "30s")
	v.SetDefault("redis.breaker_threshold", 3)
	v.SetDefault("redis.breaker_cooldown", "30s")
	v.SetDefault("order.timeout", "30m")
	v.SetDefault("order.scan_interval", "5m")
	v.SetDefault("order.scan_batch", 200)
	v.SetDefault("order.scan_interval_degraded", "10s")
	v.SetDefault("order.idempotency_ttl", "24h")
	v.SetDefault("order.idempotency_lock_ttl", "60s")
	v.SetDefault("mq.enabled", false)
	v.SetDefault("mq.name_server", "127.0.0.1:9876")
	v.SetDefault("mq.producer_group", "mall-producer")
	v.SetDefault("mq.consumer_group", "mall-order-timeout")
	v.SetDefault("mq.topic", "mall_order_timeout")
	v.SetDefault("mq.delay_level", 0)
	v.SetDefault("mq.log_level", "warn")
	v.SetDefault("stock.enabled", false)
	v.SetDefault("stock.reserve_ttl", "0s")
	v.SetDefault("stock.reconcile_interval", "1m")
	v.SetDefault("stock.reconcile_batch", 500)
	v.SetDefault("jwt.secret", "")
	v.SetDefault("jwt.issuer", "")
	v.SetDefault("jwt.expire", "24h")
}

// isLogLevel 判断日志级别字符串是否合法。
func isLogLevel(level string) bool {
	switch strings.ToLower(level) {
	case "debug", "info", "warn", "error":
		return true
	default:
		return false
	}
}

// validate 做启动期兜底，配置不合法直接失败，不允许“带病启动”。
func (c *Config) validate() error {
	switch {
	case strings.TrimSpace(c.Server.Addr) == "":
		return fmt.Errorf("config: server.addr 不能为空")
	case c.Server.ReadTimeout <= 0 || c.Server.ReadHeaderTimeout <= 0 || c.Server.WriteTimeout <= 0 || c.Server.IdleTimeout <= 0 || c.Server.ShutdownTimeout <= 0:
		return fmt.Errorf("config: server.read_timeout/read_header_timeout/write_timeout/idle_timeout/shutdown_timeout 必须大于 0")
	case c.Metrics.Enabled && !strings.HasPrefix(c.Metrics.Path, "/"):
		return fmt.Errorf("config: metrics.path 必须以 / 开头（当前 %q）", c.Metrics.Path)
	case c.RateLimit.Enabled && (c.RateLimit.LoginRate <= 0 || c.RateLimit.LoginBurst <= 0):
		return fmt.Errorf("config: ratelimit 启用时 login_rate/login_burst 必须大于 0")
	case c.RateLimit.Enabled && (c.RateLimit.RegisterRate <= 0 || c.RateLimit.RegisterBurst <= 0):
		return fmt.Errorf("config: ratelimit 启用时 register_rate/register_burst 必须大于 0")
	case c.RateLimit.Enabled && (c.RateLimit.OrderRate <= 0 || c.RateLimit.OrderBurst <= 0):
		return fmt.Errorf("config: ratelimit 启用时 order_rate/order_burst 必须大于 0")
	case c.Payment.Enabled && strings.TrimSpace(c.Payment.CallbackSecret) == "":
		return fmt.Errorf("config: payment 启用时 callback_secret 不能为空")
	case c.Payment.Enabled && c.Payment.MaxSkew <= 0:
		return fmt.Errorf("config: payment 启用时 max_skew 必须大于 0")
	case c.IsProd() && c.Payment.MockPayEnabled:
		return fmt.Errorf("config: 生产环境必须关闭 payment.mock_pay_enabled（模拟支付接口）")
	case c.IsProd() && c.Payment.Enabled && c.Payment.CallbackSecret == "mall-dev-pay-secret":
		return fmt.Errorf("config: 生产环境必须替换默认 payment.callback_secret")
	case c.MySQL.Host == "" || c.MySQL.User == "" || c.MySQL.Database == "":
		return fmt.Errorf("config: mysql.host/user/database 不能为空")
	case c.IsProd() && (strings.EqualFold(c.MySQL.User, "root") || c.MySQL.Password == "123456"):
		return fmt.Errorf("config: 生产环境必须使用非 root MySQL 用户和非演示密码")
	case c.IsProd() && strings.TrimSpace(c.Redis.Password) == "":
		return fmt.Errorf("config: 生产环境必须配置 Redis 密码")
	case c.MySQL.Port <= 0:
		return fmt.Errorf("config: mysql.port 非法: %d", c.MySQL.Port)
	case c.Redis.Port <= 0:
		return fmt.Errorf("config: redis.port 非法: %d", c.Redis.Port)
	case c.Redis.DialTimeout <= 0:
		return fmt.Errorf("config: redis.dial_timeout 必须大于 0")
	case c.Redis.ProductTTL <= 0:
		return fmt.Errorf("config: redis.product_ttl 必须大于 0")
	case c.Redis.NullTTL <= 0:
		return fmt.Errorf("config: redis.null_ttl 必须大于 0")
	case c.Redis.LockTTL < 2*time.Second:
		return fmt.Errorf("config: redis.lock_ttl 不能小于 2s（刷新超时按 2/3 推导，太小会导致刷新频繁超时）")
	case c.Redis.StaleRetention <= 0:
		return fmt.Errorf("config: redis.stale_retention 必须大于 0")
	case c.Redis.ListTTL <= 0:
		return fmt.Errorf("config: redis.list_ttl 必须大于 0")
	case c.Redis.JitterRatio < 0:
		return fmt.Errorf("config: redis.jitter_ratio 不能为负数")
	case c.Redis.BreakerThreshold <= 0:
		return fmt.Errorf("config: redis.breaker_threshold 必须大于 0")
	case c.Redis.BreakerCooldown <= 0:
		return fmt.Errorf("config: redis.breaker_cooldown 必须大于 0")
	case c.Order.Timeout <= 0:
		return fmt.Errorf("config: order.timeout 必须大于 0")
	case c.Order.ScanInterval <= 0:
		return fmt.Errorf("config: order.scan_interval 必须大于 0")
	case c.Order.ScanBatch <= 0:
		return fmt.Errorf("config: order.scan_batch 必须大于 0")
	case c.Order.ScanIntervalDegraded <= 0:
		return fmt.Errorf("config: order.scan_interval_degraded 必须大于 0")
	case c.Order.IdempotencyTTL <= 0:
		return fmt.Errorf("config: order.idempotency_ttl 必须大于 0")
	case c.Order.IdempotencyLockTTL <= 0:
		return fmt.Errorf("config: order.idempotency_lock_ttl 必须大于 0")
	case c.MQ.Enabled && strings.TrimSpace(c.MQ.NameServer) == "":
		return fmt.Errorf("config: mq.name_server 不能为空")
	case c.MQ.Enabled && (c.MQ.ProducerGroup == "" || c.MQ.ConsumerGroup == "" || c.MQ.Topic == ""):
		return fmt.Errorf("config: mq.producer_group/consumer_group/topic 不能为空")
	case c.MQ.DelayLevel < 0 || c.MQ.DelayLevel > 18:
		return fmt.Errorf("config: mq.delay_level 必须在 0~18 之间（0 表示自动映射）")
	case c.MQ.LogLevel != "" && !isLogLevel(c.MQ.LogLevel):
		return fmt.Errorf("config: mq.log_level 只能是 debug/info/warn/error（当前 %q）", c.MQ.LogLevel)
	case c.Stock.ReconcileInterval <= 0:
		return fmt.Errorf("config: stock.reconcile_interval 必须大于 0")
	case c.Stock.ReconcileBatch <= 0:
		return fmt.Errorf("config: stock.reconcile_batch 必须大于 0")
	// 令牌必须活得比订单久，否则订单还没超时，令牌先没了，对账会把可用量写大
	case c.Stock.Enabled && c.Stock.ReserveTTL > 0 && c.Stock.ReserveTTL <= c.Order.Timeout:
		return fmt.Errorf("config: stock.reserve_ttl 必须大于 order.timeout（当前 %s <= %s）",
			c.Stock.ReserveTTL, c.Order.Timeout)
	case c.Server.Mode != "debug" && c.Server.Mode != "release" && c.Server.Mode != "test":
		return fmt.Errorf("config: server.mode 只能是 debug/release/test")
	case c.IsProd() && (c.JWT.Secret == "change-me-in-prod" || c.JWT.Secret == "mall-demo-secret-key-please-change"):
		return fmt.Errorf("config: 生产环境必须替换默认 jwt.secret")
	case c.IsProd() && len(c.JWT.Secret) < 32:
		return fmt.Errorf("config: 生产环境 jwt.secret 长度至少 32 位")
	case len(c.JWT.Secret) < 16:
		return fmt.Errorf("config: jwt.secret 长度至少 16 位")
	case c.IsProd() && strings.TrimSpace(c.JWT.Issuer) == "":
		return fmt.Errorf("config: 生产环境 jwt.issuer 不能为空")
	case c.JWT.Expire <= 0:
		return fmt.Errorf("config: jwt.expire 必须大于 0")
	}
	for _, raw := range c.Server.TrustedProxies {
		proxy := strings.TrimSpace(raw)
		if proxy == "" {
			return fmt.Errorf("config: server.trusted_proxies 不能包含空值")
		}
		if strings.Contains(proxy, "/") {
			if _, _, err := net.ParseCIDR(proxy); err != nil {
				return fmt.Errorf("config: server.trusted_proxies 含非法 CIDR %q", raw)
			}
			continue
		}
		if net.ParseIP(proxy) == nil {
			return fmt.Errorf("config: server.trusted_proxies 含非法 IP %q", raw)
		}
	}
	return nil
}
