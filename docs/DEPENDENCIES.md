# 依赖清单（说明用途，版本以 go.mod 为准）

## 直接依赖

| 模块 | 用途 |
| --- | --- |
| github.com/gin-gonic/gin | HTTP 框架、路由、中间件 |
| gorm.io/gorm + gorm.io/driver/mysql | ORM 与 MySQL 驱动 |
| github.com/spf13/viper | yaml 配置 + 环境变量覆盖 |
| go.uber.org/zap + gopkg.in/natefinch/lumberjack.v2 | 结构化日志与按大小切割 |
| github.com/golang-jwt/jwt/v5 | JWT 签发与校验 |
| golang.org/x/crypto | bcrypt 密码哈希 |
| github.com/redis/go-redis/v9 | Redis 客户端（缓存、闸门、幂等键） |
| github.com/apache/rocketmq-client-go/v2 | 延迟消息：订单超时取消 |
| github.com/prometheus/client_golang | 指标采集与 /metrics 暴露 |
| golang.org/x/sync | singleflight：缓存回源合并 |

## 仅测试使用

| 模块 | 用途 |
| --- | --- |
| github.com/alicebob/miniredis/v2 | 内存 Redis（含 Lua），单元测试不依赖容器 |
