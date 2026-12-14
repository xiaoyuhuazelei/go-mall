# go-mall

[![CI](https://github.com/xiaoyuhuazelei/go-mall/actions/workflows/ci.yml/badge.svg)](https://github.com/xiaoyuhuazelei/go-mall/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

Go 1.22 + Gin + GORM 商城后端：缓存击穿保护、库存防超卖、RocketMQ 超时取消、Prometheus 指标。

> 用于面试展示的完整后端项目：分层清晰、边界明确、关键路径可验证。
> 69 项端到端断言 + 并发压测 + 超时链路自动化测试。

## 功能亮点

- **分层**：`router → controller → service → repository → model`，`pkg/*` 不反向依赖 `internal/*`
- **缓存**：商品详情 cache-aside，singleflight 合并回源 + 分布式锁 + 逻辑过期后台刷新 + 列表版本号
- **库存**：`stock / locked_stock / sales` 三态 + 条件 UPDATE，Redis 准入闸门（fail-open）与对账收敛
- **订单**：状态机 CAS，RocketMQ 延迟消息取消 + 扫表兜底，MQ 不可用自动降频
- **可观测**：zap 结构化日志 + `request_id`，Prometheus 12 类指标
- **测试**：smoke 69 项、并发防超卖压测、超时链路脚本，以及一键清库脚本

## 技术栈

| 类别 | 选型 |
| --- | --- |
| 语言 / 框架 | Go 1.22 / Gin v1.10 |
| ORM | GORM v1.25 + MySQL 驱动 |
| 配置 | viper（yaml + 环境变量覆盖，启动即校验） |
| 日志 | zap + lumberjack（JSON、分级、按大小切割） |
| 鉴权 | JWT HS256（golang-jwt/v5） |
| 密码 | bcrypt |
| 缓存 | Redis 7 + go-redis（商品详情 cache-aside，singleflight + 分布式锁） |

## 目录结构

```text
cmd/api             入口：装配依赖、启动、优雅退出
config              viper 配置加载与校验
internal/model      GORM 实体
internal/dto        请求/响应结构体与校验
internal/repository 数据访问（接口 + GORM 实现）
internal/service    业务逻辑、事务、领域错误
internal/controller HTTP 参数绑定与响应封装
internal/middleware 中间件（request_id / 访问日志 / 恢复 / CORS / JWT）
internal/router     路由注册与 controller 注入
pkg                 logger / errs / response / database / cache / mq / stock / ctxdata / utils
deploy              docker-compose 与初始化 SQL
scripts             接口冒烟测试（TypeScript + ts-node）
```

## 分层约定

```text
router → controller → service → repository → model
```

- controller 不出现 `gorm`，service 不出现 `gin`
- repository 只返回底层错误，业务错误由 service 转换
- `pkg/*` 不 import `internal/*`
- 事务统一走 `database.Tx(ctx, db, fn)`，repository 用 `database.From(ctx, db)` 自动复用事务连接

## 环境要求

| 依赖 | 版本 | 说明 |
| --- | --- | --- |
| Go | 1.22+ | 编译运行 |
| MySQL | 8.0 | 建议用 Docker |
| Redis | 7.x | 商品详情缓存；连不上会降级为无缓存模式 |
| RocketMQ | 4.9.7 | 订单超时延迟消息；连不上自动降级为扫表 |
| Node | 14+ | 仅测试脚本需要 |

## 快速开始

### 方式一：本机 Go 运行（Windows PowerShell）

```powershell
# 1. 启动 MySQL / Redis / RocketMQ（broker 依赖 namesrv）
docker compose -f deploy/docker-compose.yml up -d

# 2. 准备配置
Copy-Item config/config.example.yaml config/config.yaml

# 3. 拉依赖并运行
go mod tidy
go run ./cmd/api -config config/config.yaml
```

> 容器**首次**启动（数据卷为空）会自动执行 `deploy/sql`；数据卷已存在时不会重跑，
> 需要用 `scripts/db-init.ts` 手动导入（幂等，可重复执行）。
>
> RocketMQ 首次拉依赖：`go get github.com/apache/rocketmq-client-go/v2@v2.1.2 && go mod tidy`。
> 本地不启动 RocketMQ 时，把 `config.yaml` 里的 `mq.enabled` 设为 `false`，
> 订单超时自动退回扫表模式（启动日志会打 WARN，不影响功能）。

### 方式二：Docker 一键启动（MySQL + Redis + 两个 app 实例）

```powershell
docker compose -f deploy/docker-compose.yml up -d --build
curl.exe http://127.0.0.1:8080/healthz   # app1
curl.exe http://127.0.0.1:8081/healthz   # app2
```

- 多阶段构建：`golang:1.22-alpine` 编译 → `alpine` 运行，镜像约 20MB；
- **两个 app 实例共用同一个 MySQL 与 Redis**，用来演示「singleflight 只在本进程生效，跨实例靠 Redis 分布式锁」；
- 容器内配置全部走环境变量（`MALL_MYSQL_HOST=mysql`、`MALL_REDIS_HOST=redis` 等），不依赖挂载配置文件；
- RocketMQ 的 broker 以 `user: root` 运行：命名卷 `/home/rocketmq/store` 首次创建是 root 属主，用镜像默认用户会因无写权限启动失败（退出码 253，且 `docker logs` 为空，真实日志在 `/home/rocketmq/logs/rocketmqlogs/broker.log`）；
- compose 里的 MySQL 密码与 JWT secret 仅供本地演示，生产请换成密钥管理。

停止：

```bash
docker compose -f deploy/docker-compose.yml down      # 保留数据卷
docker compose -f deploy/docker-compose.yml down -v   # 连数据一起删
```

## 命令速查（Windows PowerShell，可直接整段粘贴）

### 1. 本机启动（MySQL 容器 + Go 进程）

```powershell
cd E:\wxworkspace\mall
Copy-Item config/config.example.yaml config/config.yaml -Force
docker compose -f deploy/docker-compose.yml up -d mysql redis
go mod tidy
go run ./cmd/api -config config/config.yaml
```

### 2. 构建与静态检查

```powershell
cd E:\wxworkspace\mall
go build ./...
go vet ./...
gofmt -l .
```

### 3. Docker 起全栈（MySQL + Redis + app1/app2）

```powershell
cd E:\wxworkspace\mall
docker compose -f deploy/docker-compose.yml up -d --build
docker compose -f deploy/docker-compose.yml logs -f app1
docker compose -f deploy/docker-compose.yml down
```

### 4. 测试（建表 → 冒烟 → 并发压测）

```powershell
cd E:\wxworkspace\mall\scripts
npm install
npx ts-node --transpile-only db-init.ts
npx ts-node --transpile-only smoke.ts
npx ts-node --transpile-only load.ts --concurrency 20 --stock 5
```

### 5. 数据库排查

```powershell
chcp 65001   # Windows 控制台默认 GBK，先切到 UTF-8，否则中文显示为乱码
docker exec -it mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456 -e "SHOW TABLES FROM mall;"
docker exec -it mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456 -e "SELECT id,username,status FROM mall.users;"
docker compose -f deploy/docker-compose.yml logs -f mysql
```

### 6. 缓存验证

```powershell
cd E:\wxworkspace\mall
# 第一次 MISS（回源数据库并写缓存），第二次 HIT
curl.exe -i http://127.0.0.1:8080/api/v1/products/1 | Select-String "X-Cache"
curl.exe -i http://127.0.0.1:8080/api/v1/products/1 | Select-String "X-Cache"

# 两个实例共享缓存：从 app2 读同一个商品，也应该是 HIT
curl.exe -i http://127.0.0.1:8081/api/v1/products/1 | Select-String "X-Cache"

# 直接看 Redis 里的 key 与 TTL（生产别用 KEYS，会阻塞，用 --scan）
docker exec -it mall-redis redis-cli --scan --pattern "mall:product:*"
docker exec -it mall-redis redis-cli TTL "mall:product:detail:1"

# 熔断验证：停掉 Redis，前 3 次请求会慢，之后直接走数据库（不再等超时）
docker stop mall-redis
Measure-Command { curl.exe -s -o NUL http://127.0.0.1:8080/api/v1/products/1 }
docker start mall-redis
```

> Windows 自带的 `make` 不可用，上面的 `make xxx` 仅作 Unix/macOS 参考。

### 7. 逻辑过期验证

把逻辑 TTL 调成 2 秒（改完需要重启服务）：

```powershell
$env:MALL_REDIS_PRODUCT_TTL = "2s"
go run ./cmd/api -config config/config.yaml
```

另开终端观察状态变化：

```powershell
curl.exe -i http://127.0.0.1:8080/api/v1/products/1 | Select-String "X-Cache"   # MISS
Start-Sleep -Seconds 3
curl.exe -i http://127.0.0.1:8080/api/v1/products/1 | Select-String "X-Cache"   # STALE（旧值 + 后台刷新）
curl.exe -i http://127.0.0.1:8080/api/v1/products/1 | Select-String "X-Cache"   # HIT
```

> 逻辑过期后 key 还会按 `redis.stale_retention`（默认 5m）保留，**只有在这个窗口内才能看到 STALE**；
> 超过物理保留时间 key 被回收，读到的就是 MISS。

列表缓存（没有逻辑过期，只会 HIT / MISS）：

```powershell
curl.exe -i "http://127.0.0.1:8080/api/v1/products?page=1&size=10" | Select-String "X-Cache"   # MISS
curl.exe -i "http://127.0.0.1:8080/api/v1/products?page=1&size=10" | Select-String "X-Cache"   # HIT
# 改任意商品后，版本号 mall:ver:product:list 自增，旧列表 key 失效
curl.exe -i "http://127.0.0.1:8080/api/v1/products?page=1&size=10" | Select-String "X-Cache"   # 又是 MISS
```

### 8. 订单超时验证（RocketMQ 延迟消息 + 扫表兜底）

先跑脚本（会自动建号、下单、等超时、核对库存与销量，约 2.5 分钟）：

```powershell
cd scripts
npx ts-node --transpile-only mq-test.ts        # 或 npm run mq-test
```

手动验证的话，把 `config/config.yaml` 的超时改成 1 分钟（RocketMQ 最小档位就是 1m），重启服务：

```yaml
order:
  timeout: 1m
  scan_interval: 5s
```

启动日志应出现：

```json
{"msg":"订单超时扫描已启动","timeout":"1m0s","interval":"5s","degraded_interval":"10s","mq_healthy":true}
{"msg":"RocketMQ 消费者已启动","group":"mall-order-timeout"}
```

下单后不支付，等待约 1 分钟，观察：

```powershell
# Redis 与 MySQL 的库存都恢复，locked_stock 归零，订单状态变 2
docker exec mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456 -e `
  "SELECT id,stock,locked_stock,sales FROM mall.products WHERE id=<id>;"
docker exec mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456 -e `
  "SELECT id,order_no,status FROM mall.orders ORDER BY id DESC LIMIT 3;"
```

降级验证：把 `mq.enabled` 改成 `false` 重启，日志会打 WARN，扫描间隔自动切到
`scan_interval_degraded`，超时仍能被取消——这就是"MQ 挂了不阻塞下单"。

### 9. 库存一致性排错

取消订单时如果看到这两类日志：

| 日志 | 含义 | 是否需要处理 |
| --- | --- | --- |
| `商品已删除，跳过释放锁定库存` | 商品被删了但订单还在，无处可还 | 不需要，订单照常取消 |
| `释放锁定库存失败：locked_stock 不足` | 数据本身不一致（常见于手工改过库存） | 需要核对后修正 |

核对某个商品：

```sql
SELECT id, stock, locked_stock, sales, status, deleted_at FROM mall.products WHERE id = <id>;

SELECT o.id, o.status, oi.product_id, oi.quantity
  FROM mall.orders o
  JOIN mall.order_items oi ON oi.order_id = o.id
 WHERE o.status = 0 AND oi.product_id = <id>;
```

正常情况：`locked_stock` 应等于该商品「待支付订单的 quantity 之和」。

```powershell
docker exec mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456 -e `
  "SELECT stock, locked_stock, sales FROM mall.products WHERE id = <id>;"
```

> 已知历史问题：早期 `load.ts` 用卖家 token 取消买家订单（会 404），随后又删除了商品，
> 导致待支付订单挂在已删除商品上。现在脚本已改为用买家 token 取消、取消失败就不删商品，
> 服务端也不会再因为这种情况卡死取消流程。

### 10. 清库（数据库 + Redis + RocketMQ）

不可撤销，默认只打印计划，必须加 `--yes`：

```powershell
cd scripts
npx ts-node --transpile-only reset.ts          # 只看计划
npx ts-node --transpile-only reset.ts --yes    # 执行
```

会清空：6 张表（`TRUNCATE`）、`mall:*` 全部缓存与库存 key、RocketMQ 的 topic / 重试 topic / 消费组并重建。
`--keep-users` 保留用户，`--skip-redis` / `--skip-mq` 跳过对应组件。详见 [scripts/README.md](scripts/README.md) 第九节。

### 11. 指标（Prometheus）

`metrics.enabled: true` 时暴露 `/metrics`（不需要鉴权，仅限内网）：

```powershell
curl http://127.0.0.1:8080/metrics | Select-String "mall_"
```

跑一次 `smoke.ts` 后应能看到 `mall_http_requests_total`、`mall_cache_requests_total`、`mall_orders_created_total` 有数据。
指标清单与 PromQL 示例见 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) 第 10.2 节。

## 接口

| 方法 | 路径 | 鉴权 | 说明 |
| --- | --- | --- | --- |
| POST | /api/v1/users | - | 创建用户 |
| GET | /api/v1/users | - | 用户分页 |
| GET | /api/v1/users/:id | - | 用户详情 |
| POST | /api/v1/auth/login | - | 登录，返回 JWT |
| GET | /api/v1/profile | ✅ | 当前登录用户 |
| POST | /api/v1/categories | ✅ | 创建分类 |
| GET | /api/v1/categories | - | 分类列表 |
| PUT | /api/v1/categories/:id | ✅ | 更新分类 |
| DELETE | /api/v1/categories/:id | ✅ | 删除分类（有子分类/商品则拒绝） |
| POST | /api/v1/products | ✅ | 创建商品（默认下架） |
| GET | /api/v1/products | - | 商品列表（仅上架，支持 keyword/category_id/min_price/max_price/sort） |
| GET | /api/v1/products/:id | - | 商品详情 |
| PUT | /api/v1/products/:id | ✅ | 更新商品 |
| PATCH | /api/v1/products/:id/status | ✅ | 上下架（库存为 0 不可上架） |
| DELETE | /api/v1/products/:id | ✅ | 删除商品（软删除） |
| POST | /api/v1/cart/items | ✅ | 加购（已存在则累加） |
| GET | /api/v1/cart | ✅ | 购物车列表（实时价格/库存） |
| PUT | /api/v1/cart/items/:id | ✅ | 修改数量（1~99） |
| DELETE | /api/v1/cart/items/:id | ✅ | 删除购物车项 |
| DELETE | /api/v1/cart | ✅ | 清空购物车 |
| POST | /api/v1/orders | ✅ | 从购物车下单（事务内锁定库存），支持 `Idempotency-Key` 头去重 |
| GET | /api/v1/orders | ✅ | 我的订单分页 |
| GET | /api/v1/orders/:id | ✅ | 订单详情（含明细快照） |
| POST | /api/v1/orders/:id/cancel | ✅ | 取消订单并释放锁定库存 |
| POST | /api/v1/orders/:id/pay | ✅ | 模拟支付（待支付 → 已支付，锁定库存转销量） |
| GET | /healthz | - | 健康检查 |
| GET | /metrics | - | Prometheus 指标（`metrics.enabled` 打开时） |

鉴权方式：请求头 `Authorization: Bearer <token>`。

商品详情 `GET /api/v1/products/:id` 与列表 `GET /api/v1/products` 都会返回 `X-Cache: HIT|MISS|STALE` 响应头，用于观察缓存是否命中（STALE 表示逻辑过期，已返回旧值并在后台刷新；列表缓存没有逻辑过期，只会 HIT/MISS）。

```powershell
# 注册
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/api/v1/users `
  -ContentType 'application/json' `
  -Body '{"username":"alice","password":"123456","nickname":"Alice"}'

# 登录并保存 token
$login = Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/api/v1/auth/login `
  -ContentType 'application/json' `
  -Body '{"username":"alice","password":"123456"}'
$token = $login.data.token

# 访问受保护接口
Invoke-RestMethod -Uri http://127.0.0.1:8080/api/v1/profile `
  -Headers @{ Authorization = "Bearer $token" }
```

## 统一响应与错误码

```json
{
  "code": 0,
  "message": "ok",
  "data": {},
  "request_id": "3f93d7d98cb5b6250b4873f7c2368492"
}
```

| 段位 | 范围 | 说明 |
| --- | --- | --- |
| 1xxxx | 10000-10005 | 通用：内部错误、参数错误、404、401、403、限流 |
| 2xxxx | 20001-20005 | 用户：不存在、已存在、密码错误、token 无效、账号禁用 |
| 3xxxx | 30001-30007 | 分类与商品：不存在、重名、有子分类/商品、价格非法、库存非法 |
| 4xxxx | 40001-40007 | 购物车与订单：项不存在、数量非法、订单不存在、库存不足、已下架、状态非法、购物车为空 |

## 测试

单元测试（miniredis，不需要起容器）：

```powershell
go test ./... -race
```

端到端脚本（需要 MySQL / Redis / RocketMQ 与服务已启动）：

```powershell
cd scripts
npm install                                    # 仅首次
npx ts-node --transpile-only db-init.ts        # 建表（幂等）
npx ts-node --transpile-only smoke.ts          # 69 项端到端断言（含缓存与失效断言）
npx ts-node --transpile-only load.ts --concurrency 20 --stock 5   # 并发防超卖
npx ts-node --transpile-only idem-test.ts                        # 幂等键：并发同 key 只下一单
```

详见 [scripts/README.md](scripts/README.md)。

## 配置覆盖

环境变量优先于 yaml，前缀 `MALL_`、层级用下划线：

```powershell
$env:MALL_MYSQL_PASSWORD = "xxxx"
go run ./cmd/api -config config/config.yaml
```

缓存熔断也支持覆盖，例如把冷却缩短到 10 秒：

```powershell
$env:MALL_REDIS_BREAKER_COOLDOWN = "10s"
$env:MALL_REDIS_BREAKER_THRESHOLD = "5"
```

订单超时参数同样可覆盖（演示时可以缩短到 1 分钟）：

```powershell
$env:MALL_ORDER_TIMEOUT = "1m"
$env:MALL_ORDER_SCAN_INTERVAL = "5s"
$env:MALL_ORDER_SCAN_BATCH = "100"
```

RocketMQ 相关：

```powershell
$env:MALL_MQ_ENABLED = "true"
$env:MALL_MQ_NAME_SERVER = "127.0.0.1:9876"
$env:MALL_MQ_LOG_LEVEL = "warn"   # RocketMQ SDK 自身日志；抓消费细节时调 debug
```

库存准入闸门与对账：

```powershell
$env:MALL_STOCK_ENABLED = "true"          # false 则退回纯 MySQL 条件更新
$env:MALL_STOCK_RESERVE_TTL = "40m"       # 0 表示 order.timeout + 10m
$env:MALL_STOCK_RECONCILE_INTERVAL = "1m" # 对账间隔（按 id 游标轮转）
$env:MALL_STOCK_RECONCILE_BATCH = "500"   # 每轮处理商品数
```

Prometheus 指标：

```powershell
$env:MALL_METRICS_ENABLED = "true"
$env:MALL_METRICS_PATH = "/metrics"
```

## 文档

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)：**架构与实现原理（长期维护，改功能时同步更新）**
- [scripts/README.md](scripts/README.md)：测试脚本用法（建表 / 冒烟 / 压测 / 超时验证）
- [docs/interview.md](docs/interview.md)：设计与面试讲解提纲
- [docs/DEPENDENCIES.md](docs/DEPENDENCIES.md)：依赖清单与用途
