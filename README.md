[English](README.en.md) | 简体中文

# go-mall

[![CI](https://github.com/xiaoyuhuazelei/go-mall/actions/workflows/ci.yml/badge.svg)](https://github.com/xiaoyuhuazelei/go-mall/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

Go 1.26 + Gin + GORM 商城后端：多规格 SKU、缓存击穿保护、SKU 级库存防超卖、RocketMQ 超时取消、Prometheus/Grafana 监控。

> 用于面试展示的完整后端项目：分层清晰、边界明确、关键路径可验证。
> 82 项冒烟断言 + 多规格 SKU/优惠券/支付回调/地址簿/收藏专项断言 + 并发防超卖正确性验证 + 超时链路自动化测试。
>
> 配套管理后台：`admin/`（Vue 3 + TypeScript + Element Plus），覆盖登录、数据概览、商品、分类、订单、优惠券与用户管理。
>
> 配套用户商城前端：`mall-web/`（Vue 3 + TypeScript + Vite + Pinia），覆盖首页、分类搜索、商品详情、购物车、结算下单、优惠券、收藏、订单、登录注册与个人中心，采用自绘的奶油/朱红商城视觉。

## 功能亮点

- **分层**：`router → controller → service → repository → model`，`pkg/*` 不反向依赖 `internal/*`
- **缓存**：商品详情 cache-aside，singleflight 合并回源 + 分布式锁 + 逻辑过期后台刷新 + 列表版本号
- **库存**：SKU 级 `stock / locked_stock / sales` 三态 + 条件 UPDATE，Redis 准入闸门（fail-open）与 SKU 级对账收敛
- **商品**：多规格 SKU（独立价格/库存/销量，旧商品自动补默认规格），分类树（最多 3 级、移动防环），按父分类筛选自动包含子分类
- **订单**：状态机 CAS（待支付→已支付→已发货→已完成 / 已取消），RocketMQ 延迟消息取消 + 扫表兜底，MQ 不可用自动降频
- **地址簿**：收货地址增删改查 + 默认地址事务切换，下单传 `address_id` 生成收货快照，删除地址不影响历史订单
- **优惠券**：满减券领券中心、每人每券限领 1 张、原子扣减库存；下单核销、取消/超时退回，支付后保持已使用；停发只阻止新领取，不影响已领取的券
- **收藏**：登录用户收藏/取消收藏商品，`(user_id, product_id)` 唯一键兜底并发幂等；收藏列表分页、读取当前商品并保留已下架商品，软删除商品自动过滤
- **支付回调**：模拟网关回调，HMAC-SHA256 验签 + 时间戳防重放 + 金额核对，重复回调幂等
- **可观测**：zap 结构化日志 + `request_id`，15 类自定义 Prometheus 指标（另含 Go/process collector）；Compose 内置 Prometheus + Grafana，自动加载看板与 7 条基础告警规则
- **防护**：登录按 IP、下单按用户的 Redis 令牌桶限流，Redis 不可用自动 fail-open
- **测试**：smoke 82 项、多规格 SKU 专项、优惠券 52 项、支付回调 17 项、收货地址 24 项、用户收藏专项、并发防超卖正确性验证、超时链路脚本，以及一键清库脚本
- **管理后台**：Vue 3 + TypeScript + Element Plus，管理员专用接口、角色即时生效、商品/SKU、分类、订单、优惠券、用户管理与数据概览
- **用户商城**：Vue 3 + TypeScript + Vite + Pinia，自定义奶油/朱红商城视觉；覆盖浏览、搜索、SKU 选择、购物车、结算、优惠券、订单、收货地址与账号的完整购物链路
- **部署**：独立 `nginx` 网关容器，统一提供 `/admin/`（管理后台）、`/mall/`（用户商城前端）和 `/api/`（后端）三个路径；Prometheus/Grafana 监控栈随全栈 Compose 启动

> 多规格 SKU 前后端已贯通：管理后台提供 SKU 编辑表格，`mall-web` 商品详情支持规格选择，购物车/订单展示 SKU 快照；旧 `product_id` 加购接口仍保留兼容。

## 技术栈

| 类别 | 选型 |
| --- | --- |
| 语言 / 框架 | Go 1.26 / Gin v1.10 |
| ORM | GORM v1.25 + MySQL 驱动 |
| 配置 | viper（yaml + 环境变量覆盖，启动即校验） |
| 日志 | zap + lumberjack（JSON、分级、按大小切割） |
| 鉴权 | JWT HS256（golang-jwt/v5） |
| 密码 | bcrypt |
| 缓存 | Redis 7 + go-redis（商品详情 cache-aside，singleflight + 分布式锁） |
| 管理后台 | Vue 3 + TypeScript + Vite + Element Plus + Pinia（`admin/`） |
| 用户商城前端 | Vue 3 + TypeScript + Vite + Pinia + Vue Router + Axios（`mall-web/`） |
| 网关 | Nginx 1.27，独立容器，统一提供 `/admin/`、`/mall/`、`/api/` 三个路径 |
| 监控 | Prometheus v2.54 + Grafana 11.2（Compose 服务，自动 provisioning 数据源/看板/告警规则） |

## 目录结构

```text
cmd/api             入口：装配依赖、启动、优雅退出
config              viper 配置加载与校验
internal/model      GORM 实体
internal/dto        请求/响应结构体与校验
internal/repository 数据访问（接口 + GORM 实现）
internal/service    业务逻辑、事务、领域错误
internal/controller HTTP 参数绑定与响应封装
internal/middleware 中间件（request_id / 访问日志 / 恢复 / CORS / JWT / 限流 / 管理员校验 / 回调验签）
internal/router     路由注册与 controller 注入
pkg                 logger / errs / response / database / cache / mq / stock / idem / ratelimit / pay / metrics / ctxdata / utils
deploy              docker-compose、初始化 SQL、RocketMQ 配置、Nginx 网关与 monitoring（Prometheus/Grafana）配置
scripts             接口冒烟测试（TypeScript + ts-node）
admin               Vue 3 管理后台（独立 npm 工程；Docker 构建产物由 Nginx 网关托管）
mall-web            Vue 3 用户商城前端（独立 npm 工程；Docker 构建产物由同一 Nginx 网关托管）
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
| Go | 1.26+ | 编译运行（`go.mod` 与 Docker 构建均为 1.26） |
| MySQL | 8.0 | 建议用 Docker |
| Redis | 7.x | 商品详情缓存；连不上会降级为无缓存模式 |
| RocketMQ | 4.9.7 | 订单超时延迟消息；连不上自动降级为扫表 |
| Node | 14+ | 仅测试脚本需要，脚本兼容 Node 14 |
| Prometheus / Grafana | v2.54.1 / 11.2.0 | 仅 Docker 全栈的监控栈；不参与 Go/前端构建 |
| Node（管理后台/用户商城） | 18.18+ | 构建/开发 `admin/` 与 `mall-web/`，Docker 构建使用 Node 20 |

> Windows PowerShell 直接运行 `npm` 可能命中 `npm.ps1`，被默认执行策略拦截。无需修改执行策略：改用 `npm.cmd`，或使用仓库自带的 `admin/start-dev.cmd`、`mall-web/start-dev.cmd`（内部固定调用 `npm.cmd`）。

## 快速开始

### 方式一：本机 Go 运行（Windows PowerShell）

```powershell
# 1. 只启动基础设施；不要把 app1/app2/nginx 一起拉起，否则会占用 8080/8081
docker compose -f deploy/docker-compose.yml up -d mysql redis namesrv broker

# 2. 准备配置
Copy-Item config/config.example.yaml config/config.yaml

# 3. 拉依赖并运行
go mod tidy
go run ./cmd/api -config config/config.yaml
```

> 容器**首次**启动（数据卷为空）会自动执行 `deploy/sql`；数据卷已存在时不会重跑，
> 需要用 `scripts/db-init.ts` 手动导入（幂等，可重复执行）；已有数据卷上的预发/临时库可加 `--no-seed` 跳过脚本导入的演示数据与管理员种子。注意：MySQL 空卷首次启动会由 entrypoint 自动执行挂载目录中的全部 SQL，`--no-seed` 不能控制这一步；生产应使用独立的 migration-only 部署和带版本记录/回滚能力的迁移工具。正式生产不能使用本地演示 Compose。
>
> RocketMQ 首次拉依赖：`go get github.com/apache/rocketmq-client-go/v2@v2.1.2 && go mod tidy`。
> 本地不启动 RocketMQ 时，把 `config.yaml` 里的 `mq.enabled` 设为 `false`，
> 订单超时自动退回扫表模式（启动日志会打 WARN，不影响功能）。

### 方式二：Docker 一键启动（MySQL + Redis + 两个 app 实例 + Nginx 网关 + 监控栈）

> 从旧版 Compose（`admin` 服务内置 Nginx）升级时，先执行 `docker rm -f mall-admin` 释放 8088；新环境可忽略。

```powershell
docker compose -f deploy/docker-compose.yml up -d --build --remove-orphans
curl.exe http://127.0.0.1:8080/healthz   # app1 liveness
curl.exe http://127.0.0.1:8080/readyz    # app1 readiness（Ping MySQL）
curl.exe http://127.0.0.1:8081/readyz    # app2 readiness（Ping MySQL）
# 管理后台：http://127.0.0.1:8088/admin/ （演示账号 admin / Admin@123456）
# 用户商城前端：http://127.0.0.1:8088/mall/
# 后端 API：http://127.0.0.1:8088/api/v1/...
# Prometheus：http://127.0.0.1:9090
# Grafana：http://127.0.0.1:3000 （默认 admin / mall-grafana，可用 GRAFANA_ADMIN_PASSWORD 覆盖）
```

- 多阶段构建：`golang:1.26-alpine` 编译 → `alpine` 运行，镜像约 20MB；
- **这份 Compose 是本地演示编排，不是生产模板**：`MALL_APP_ENV=dev`，所有宿主机端口默认只绑定 `127.0.0.1`，并自动导入演示管理员 `admin / Admin@123456`。不要直接暴露到局域网或公网；
- **两个 app 实例共用同一个 MySQL 与 Redis**，用来演示「singleflight 只在本进程生效，跨实例靠 Redis 分布式锁」；
- 容器内配置全部走环境变量（`MALL_MYSQL_HOST=mysql`、`MALL_REDIS_HOST=redis`、`MALL_SERVER_TRUSTED_PROXIES=172.16.0.0/12` 等），不依赖挂载配置文件；
- RocketMQ 的 broker 以 `user: root` 运行：命名卷 `/home/rocketmq/store` 首次创建是 root 属主，用镜像默认用户会因无写权限启动失败（退出码 253，且 `docker logs` 为空，真实日志在 `/home/rocketmq/logs/rocketmqlogs/broker.log`）；
- `nginx` 是运行时唯一的 Nginx 网关容器，统一提供三个路径：`/admin/` 管理后台、`/mall/` 用户商城前端、`/api/` 后端（upstream `mall_api` 默认轮询 `app1`/`app2`）；根路径 `/` 会跳转到 `/mall/`；
- `admin-build` 是一次性 Node 20 构建任务，把生产 base 为 `/admin/` 的 `admin/dist` 写入共享卷 `admin-dist` 后退出；`admin` 不再是常驻容器；
- `mall-build` 是另一个一次性 Node 20 构建任务，把生产 base 为 `/mall/` 的 `mall-web/dist` 写入共享卷 `mall-dist` 后退出；Nginx 同时只读挂载 `admin-dist` 与 `mall-dist`；
- 用户商城前端覆盖首页、分类搜索、商品详情、购物车、结算下单、优惠券、收藏、订单、登录注册和个人中心，只复用既有后端接口；详情见 [mall-web/README.md](mall-web/README.md)；
- 修改 `deploy/nginx/nginx.conf` 后执行 `nginx -t` + `nginx -s reload` 即可生效；首次启动数据库时 `008_admin_seed.sql` 会创建演示管理员。**生产环境部署前请删除该种子文件，或首次登录后立即改密**；
- Compose 默认 `MALL_MQ_ENABLED=false`，订单超时由扫表兜底；如需演示 RocketMQ 延迟消息，需先调整 `deploy/rocketmq/broker.conf` 的 `brokerIP1`、打开 `MALL_MQ_ENABLED=true` 并重启相关容器。默认演示不依赖 MQ，功能仍可验证；
- 监控栈：`prometheus` 抓取 `app1`/`app2` 的 `/metrics`，`grafana` 通过 provisioning 自动加载数据源与看板；两者只绑定 `127.0.0.1`，告警规则见 `deploy/monitoring/prometheus/alerts.yml`，说明见 [deploy/monitoring/README.md](deploy/monitoring/README.md)；
- Compose 里的 MySQL 密码、JWT secret、支付回调 secret 和模拟支付接口仅供本地演示。生产环境必须使用独立配置：替换全部默认密钥、关闭 `payment.mock_pay_enabled` 和前端 `VITE_MOCK_PAY_ENABLED`、移除演示种子、不要发布数据库/Redis/RocketMQ/app 端口，并在网关前加 TLS；当前模拟支付实现不包含支付流水、退款和对账。
- `scripts/db-init.ts` 是本地/预发的幂等初始化脚本，没有 migration version/rollback 记录；正式生产应换成 goose/golang-migrate/Atlas 等版本化迁移流程。

停止：

```bash
docker compose -f deploy/docker-compose.yml down      # 保留数据卷
docker compose -f deploy/docker-compose.yml down -v   # 连数据一起删
```

### 方式三：本机运行管理后台

先按方式一启动后端（或只启动 MySQL/Redis 后用 `go run` 运行 API），再启动前端：

```powershell
cd admin
npm.cmd install
npm.cmd run dev
```

打开 <http://localhost:5173>。Vite 会把 `/api` 代理到 `http://127.0.0.1:8080`。本地开发服务器仍使用根路径；Docker 生产构建的部署路径是 `/admin/`。

如果 Windows 使用 nvm 且当前默认还是 Node 14，可以直接运行仓库自带脚本，只为当前进程使用 Node 22.10.0（不改变 `nvm` 全局版本）：

```powershell
cd admin
.\start-dev.cmd              # npm run dev
.\start-dev.cmd typecheck    # vue-tsc
.\start-dev.cmd build        # typecheck + build
```

脚本说明与环境变量覆盖见 [admin/README.md](admin/README.md)。

已有数据库时需要先导入管理员种子（Docker 首次初始化数据卷时会自动执行）：

```powershell
Get-Content deploy/sql/008_admin_seed.sql -Raw |
  docker exec -i mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456
```

### 方式四：本机运行用户商城前端

先按方式一启动后端，再在另一个终端启动商城：

```powershell
cd mall-web
npm.cmd install
npm.cmd run dev
```

打开 <http://localhost:5174/>。Vite 会把 `/api` 代理到 `http://127.0.0.1:8080`。商城没有演示买家账号，可以直接在注册页创建一个；本地生产预览可用 `npm.cmd run preview`（<http://localhost:4174/mall/>）。

如果 Windows 使用 nvm 且默认仍是 Node 14，`mall-web` 同样提供只影响当前进程的 Node 22.10.0 脚本：

```powershell
cd mall-web
.\start-dev.cmd              # npm run dev
.\start-dev.cmd typecheck    # vue-tsc
.\start-dev.cmd build        # typecheck + build
.\start-dev.cmd preview      # 预览 dist/
```

详细页面、接口与部署说明见 [admin/README.md](admin/README.md) 与 [mall-web/README.md](mall-web/README.md)，Nginx 网关配置与客户端接入见 [deploy/nginx/README.md](deploy/nginx/README.md)。

## 命令速查（Windows PowerShell，可直接整段粘贴）

### 1. 本机启动（MySQL 容器 + Go 进程）

```powershell
# 在仓库根目录执行
Copy-Item config/config.example.yaml config/config.yaml -Force
docker compose -f deploy/docker-compose.yml up -d mysql redis
go mod tidy
go run ./cmd/api -config config/config.yaml
```

### 2. 构建与静态检查

```powershell
# 在仓库根目录执行
go build ./...
go vet ./...
gofmt -l .
```

管理后台与用户商城前端（需要 Node 18.18+）：

```powershell
cd admin
npm.cmd install
npm.cmd run typecheck
npm.cmd run build

cd mall-web
npm.cmd install
npm.cmd run typecheck
npm.cmd run build
```

也可以使用只影响当前进程的 Node 22.10.0 脚本：`cd admin; .\start-dev.cmd build` / `cd mall-web; .\start-dev.cmd build`。

### 3. Docker 起全栈（MySQL + Redis + app1/app2 + Nginx 网关 + 监控栈）

```powershell
# 在仓库根目录执行
docker compose -f deploy/docker-compose.yml up -d --build --remove-orphans
docker compose -f deploy/docker-compose.yml logs -f app1
docker compose -f deploy/docker-compose.yml logs --tail 100 admin-build mall-build
# 管理后台：http://127.0.0.1:8088/admin/
# 用户商城：http://127.0.0.1:8088/mall/ ；后端 API：http://127.0.0.1:8088/api/v1/...
# Prometheus：http://127.0.0.1:9090 ；Grafana：http://127.0.0.1:3000（admin / mall-grafana）
docker compose -f deploy/docker-compose.yml down
```

### 4. 测试（建表 → 冒烟 → 并发正确性验证）

```powershell
cd scripts
npm install
npx ts-node --transpile-only db-init.ts
npx ts-node --transpile-only smoke.ts
npx ts-node --transpile-only sku-test.ts
npx ts-node --transpile-only coupon-test.ts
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
# 在仓库根目录执行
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
| `SKU 不存在，跳过释放锁定库存` | 订单明细对应的 SKU 已不在（通常是迁移/手工清理） | 不需要，订单照常取消 |
| `释放锁定库存失败：locked_stock 不足` | 数据本身不一致（常见于手工改过库存） | 需要核对后修正 |

核对某个 SKU 与商品聚合库存：

```sql
SELECT id, stock, locked_stock, sales, status, deleted_at FROM mall.products WHERE id = <id>;
SELECT id, product_id, stock, locked_stock, sales, status FROM mall.product_skus WHERE product_id = <id>;

SELECT o.id, o.status, oi.product_id, oi.sku_id, oi.quantity
  FROM mall.orders o
  JOIN mall.order_items oi ON oi.order_id = o.id
 WHERE o.status = 0 AND oi.product_id = <id>;
```

正常情况：SKU 的 `locked_stock` 应等于该 SKU「待支付订单的 quantity 之和」；商品表的 `stock / locked_stock / sales` 应分别是启用 SKU 库存之和、全部 SKU 锁定之和、全部 SKU 销量之和。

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

会清空：11 张表（`order_items`、`orders`、`cart_items`、`user_coupons`、`coupons`、`user_addresses`、`user_favorites`、`product_skus`、`products`、`categories`、`users`，`TRUNCATE`）、`mall:*` 全部缓存与库存 key、RocketMQ 的 topic / 重试 topic / 消费组并重建。
`--keep-users` 保留用户，`--skip-redis` / `--skip-mq` 跳过对应组件。详见 [scripts/README.md](scripts/README.md) 第九节。

### 11. 指标与监控（Prometheus + Grafana）

`metrics.enabled: true` 时暴露 `/metrics`（不需要鉴权，仅限内网）：

```powershell
curl http://127.0.0.1:8080/metrics | Select-String "mall_"
```

跑一次 `smoke.ts` 后应能看到 `mall_http_requests_total`、`mall_cache_requests_total`、`mall_orders_created_total` 有数据。
指标清单与 PromQL 示例见 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) 第 10.2 节。

Compose 全栈启动后：

```powershell
# Prometheus 抓取 app1/app2，并加载 deploy/monitoring/prometheus/alerts.yml
# Prometheus：http://127.0.0.1:9090
# Grafana：http://127.0.0.1:3000 （admin / mall-grafana）
# 看板：Mall → Mall API Overview
curl.exe http://127.0.0.1:9090/alerts
```

监控栈的文件、告警规则、修改方式与“当前未接 Alertmanager”的边界见 [deploy/monitoring/README.md](deploy/monitoring/README.md)。

## 接口

| 方法 | 路径 | 鉴权 | 说明 |
| --- | --- | --- | --- |
| POST | /api/v1/users | - | 注册（按 IP 限流，永远只产生普通用户） |
| GET | /api/v1/users | ✅ 管理员 | 用户分页 |
| GET | /api/v1/users/:id | ✅ 管理员 | 用户详情 |
| PATCH | /api/v1/users/:id/status | ✅ 管理员 | 启用/禁用用户（不能禁用当前登录账号） |
| PATCH | /api/v1/users/:id/role | ✅ 管理员 | 授予/取消管理员角色（不能降级当前登录账号） |
| POST | /api/v1/auth/login | - | 登录，返回 JWT |
| GET | /api/v1/profile | ✅ | 当前登录用户 |
| POST | /api/v1/admin/categories | ✅ 管理员 | 创建分类（支持 `parent_id`，最多 3 级） |
| GET | /api/v1/categories | - | 分类列表（扁平，含 `parent_id`） |
| GET | /api/v1/categories/tree | - | 分类树（嵌套 `children`） |
| PUT | /api/v1/admin/categories/:id | ✅ 管理员 | 更新分类（可移动 `parent_id`，防环） |
| DELETE | /api/v1/admin/categories/:id | ✅ 管理员 | 删除分类（有子分类/商品则拒绝） |
| POST | /api/v1/admin/products | ✅ 管理员 | 创建商品（默认下架）；支持 `skus`，不传则用旧 `price`/`stock` 生成默认 SKU，商品 `price`/`stock` 返回聚合值 |
| GET | /api/v1/products | - | 商品列表（仅上架，`category_id` 自动包含子分类；支持 keyword/min_price/max_price/sort；价格/库存为聚合值） |
| GET | /api/v1/products/:id | - | 商品详情（含启用 SKU 与 `default_sku_id`） |
| PUT | /api/v1/admin/products/:id | ✅ 管理员 | 更新商品；`skus` 传全量列表（含 id 可更新已有 SKU、status 启停），旧 `price`/`stock` 仅用于单启用 SKU 兼容 |
| PATCH | /api/v1/admin/products/:id/status | ✅ 管理员 | 上下架（聚合库存为 0 不可上架） |
| DELETE | /api/v1/admin/products/:id | ✅ 管理员 | 删除商品（软删除，SKU 行保留） |
| POST | /api/v1/cart/items | ✅ | 加购（优先 `sku_id`，兼容旧 `product_id`；已存在则累加） |
| GET | /api/v1/cart | ✅ | 购物车列表（实时 SKU 价格/库存与规格） |
| PUT | /api/v1/cart/items/:id | ✅ | 修改数量（1~99） |
| DELETE | /api/v1/cart/items/:id | ✅ | 删除购物车项 |
| DELETE | /api/v1/cart | ✅ | 清空购物车 |
| GET | /api/v1/addresses | ✅ | 收货地址列表（默认地址在前） |
| POST | /api/v1/addresses | ✅ | 新增收货地址（第一条自动默认，上限 20 条） |
| PUT | /api/v1/addresses/:id | ✅ | 编辑收货地址 |
| DELETE | /api/v1/addresses/:id | ✅ | 删除收货地址（删默认地址时自动提升另一条） |
| PATCH | /api/v1/addresses/:id/default | ✅ | 设为默认地址（事务内切换） |
| GET | /api/v1/coupons | ✅ | 可领取优惠券列表（不含已过期/停发，带 `claimed`，未开始券也会展示） |
| POST | /api/v1/coupons/:id/claim | ✅ | 领取优惠券（每人每券限 1 张，原子扣减限量库存） |
| GET | /api/v1/coupons/mine | ✅ | 我的优惠券（`available` / `used` / `expired`） |
| GET | /api/v1/favorites | ✅ | 我的收藏分页（查询当前商品信息，过滤软删除商品） |
| POST | /api/v1/favorites | ✅ | 收藏商品（幂等） |
| GET | /api/v1/favorites/:product_id/status | ✅ | 查询当前用户是否已收藏 |
| DELETE | /api/v1/favorites/:product_id | ✅ | 取消收藏（幂等） |
| POST | /api/v1/orders | ✅ | 从购物车下单（事务内按 SKU 锁定库存），支持 `address_id` 收货快照、`user_coupon_id` 核销优惠券与 `Idempotency-Key` 去重 |
| GET | /api/v1/orders | ✅ | 我的订单分页 |
| GET | /api/v1/orders/:id | ✅ | 订单详情（明细含 SKU 编码/规格/单价快照） |
| POST | /api/v1/orders/:id/cancel | ✅ | 取消订单并释放锁定库存，退回该单已核销的优惠券 |
| POST | /api/v1/orders/:id/confirm | ✅ | 确认收货（已发货 → 已完成，只能确认自己的订单） |
| POST | /api/v1/orders/:id/pay | ✅ | 模拟支付（待支付 → 已支付，锁定库存转销量）；仅 `payment.mock_pay_enabled=true` 时注册，生产必须关闭 |
| POST | /api/v1/payments/callback | 签名 | 模拟支付网关回调（HMAC 签名 + 时间戳 + 金额校验，重复回调幂等） |
| GET | /api/v1/admin/dashboard | ✅ 管理员 | 管理后台数据概览与最近订单 |
| GET | /api/v1/admin/coupons | ✅ 管理员 | 优惠券分页（支持关键词与启用/停发状态筛选） |
| POST | /api/v1/admin/coupons | ✅ 管理员 | 创建满减券（面额、门槛、库存与领取时间窗） |
| PATCH | /api/v1/admin/coupons/:id/status | ✅ 管理员 | 启用/停发优惠券（停发只阻止新领取，不收回已领取的券） |
| GET | /api/v1/admin/products | ✅ 管理员 | 全部商品（含下架，返回全部 SKU 供编辑），支持关键词/分类/状态/价格筛选 |
| GET | /api/v1/admin/orders | ✅ 管理员 | 全部订单分页（支持订单号/收货人/手机号/状态筛选） |
| GET | /api/v1/admin/orders/:id | ✅ 管理员 | 订单详情（管理员视角） |
| POST | /api/v1/admin/orders/:id/ship | ✅ 管理员 | 发货（已支付 → 已发货，重复发货返回 409） |
| GET | /healthz | - | 存活检查（liveness，不检查依赖） |
| GET | /readyz | - | 就绪检查（Ping MySQL，依赖不可用返回 503） |
| GET | /metrics | - | Prometheus 指标（`metrics.enabled` 打开时） |

鉴权方式：请求头 `Authorization: Bearer <token>`（支付回调除外，用 `X-Pay-Timestamp` + `X-Pay-Signature` 验签）。
接口分三档：公开（`-`）、登录用户（`✅`）、管理员（`✅ 管理员`）；支付回调标为「签名」。

> 当前 Compose 的网关入口是 `http://127.0.0.1:8088/api/v1/...`，宿主机端口默认只绑定回环地址；管理后台与用户商城等客户端共用该入口，网关默认在 `app1` / `app2` 之间轮询。跨机访问必须在部署层显式调整端口、加 TLS 和访问控制，不要直接暴露演示配置。

**管理员**：注册接口永远只产生普通用户（`role=0`），不提供任何自助提权入口。
第一个管理员由运维改库或导入种子脚本授予；管理员接口每次请求查库校验角色和状态，降权/禁用立即生效。用户侧受保护接口也会查库校验账号状态，因此被禁用用户的旧 token 不能再下单。

本地演示可使用 `deploy/sql/008_admin_seed.sql` 创建 `admin / Admin@123456`（**生产环境请删除或立即改密**）。
已有数据库导入：

```powershell
Get-Content deploy/sql/008_admin_seed.sql -Raw |
  docker exec -i mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456
```

也可以手动把某个已注册用户设为管理员：

```powershell
docker exec mall-mysql mysql -uroot -p123456 mall -e "UPDATE users SET role=1 WHERE username='alice';"
```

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
| 1xxxx | 10000-10006 | 通用：内部错误、参数错误、404、401、403、限流、依赖未就绪（503） |
| 2xxxx | 20001-20005 | 用户：不存在、已存在、密码错误、token 无效、账号禁用 |
| 3xxxx | 30001-30012 | 分类与商品：不存在、重名、有子分类/商品、价格非法、库存非法、分类层级超限、SKU 不存在/停用/编码或规格重复 |
| 4xxxx | 40001-40014 | 购物车、订单、地址与优惠券：项不存在、数量非法、订单不存在、库存不足、已下架、状态非法、购物车为空、幂等请求处理中、收货地址不存在、优惠券不存在、已领完、重复领取、不可用、未达门槛 |
| 5xxxx | 50001-50002 | 支付回调：验签失败（401）、金额与订单不一致（400） |

## 测试

单元测试（miniredis，不需要起容器）：

```powershell
go test ./... -race
```

端到端脚本（需要 MySQL / Redis / RocketMQ 与服务已启动）：

```powershell
cd scripts
npm install                                    # 仅首次
npx ts-node --transpile-only db-init.ts        # 建表（幂等；生产/预发加 --no-seed）
npx ts-node --transpile-only smoke.ts          # 82 项端到端断言（含缓存与失效断言）
npx ts-node --transpile-only coupon-test.ts    # 优惠券：领取并发、下单核销、取消退回、停发与幂等（52 项）
npx ts-node --transpile-only load.ts --concurrency 20 --stock 5   # 并发防超卖
npx ts-node --transpile-only idem-test.ts                        # 幂等键：并发同 key 只下一单
npx ts-node --transpile-only ratelimit-test.ts                   # 限流：burst 之后返回 429
npx ts-node --transpile-only pay-test.ts                         # 支付回调：验签、金额、重复回调幂等（17 项）
npx ts-node --transpile-only address-test.ts                     # 收货地址：CRUD、默认切换、越权、地址快照（24 项）
```

详见 [scripts/README.md](scripts/README.md)。

GitHub Actions 流水线（`.github/workflows/ci.yml`）分 4 个 job：

- Go：`gofmt`、`go vet`、`go build`、`go test -race`；
- 前端矩阵：`admin`、`mall-web` 各自执行 `npm ci`、`npm run typecheck`、`npm run build`（Node 20）；
- 测试脚本：`scripts` 执行 `npm ci`、`npm run typecheck`；
- Compose：`docker compose -f deploy/docker-compose.yml config --quiet` 校验编排文件，并用 `jq empty` 校验 Grafana 看板 JSON。

依赖 MySQL/Redis/RocketMQ 的端到端脚本不在 CI 里运行，仍在本地按本 README 或 [scripts/README.md](scripts/README.md) 执行。

## 配置覆盖

环境变量优先于 yaml，前缀 `MALL_`、层级用下划线：

```powershell
$env:MALL_MYSQL_PASSWORD = "xxxx"
go run ./cmd/api -config config/config.yaml
```

可信代理（决定 `c.ClientIP()` 是否接受 `X-Forwarded-For`，只填网关地址/网段）：

```powershell
$env:MALL_SERVER_TRUSTED_PROXIES = "127.0.0.1,::1"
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

限流（登录/注册按 IP，下单按用户）：

```powershell
$env:MALL_RATELIMIT_LOGIN_BURST = "10"
$env:MALL_RATELIMIT_REGISTER_BURST = "20"
$env:MALL_RATELIMIT_ORDER_BURST = "50"
```

支付（模拟网关）：

```powershell
$env:MALL_PAYMENT_CALLBACK_SECRET = "your-secret"
$env:MALL_PAYMENT_MAX_SKEW = "5m"
# 模拟支付接口只用于本地演示；生产环境启动校验会拒绝 mock_pay_enabled=true
$env:MALL_PAYMENT_MOCK_PAY_ENABLED = "true"
$env:MALL_PAYMENT_ENABLED = "true"
```

## 文档

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)：**架构与实现原理（长期维护，改功能时同步更新）**
- [admin/README.md](admin/README.md)：管理后台页面、管理员种子、接口与部署说明
- [mall-web/README.md](mall-web/README.md)：用户商城前端页面、接口、本地开发与部署说明
- [deploy/nginx/README.md](deploy/nginx/README.md)：Nginx 网关三路径、配置替换与用户商城前端接入
- [deploy/monitoring/README.md](deploy/monitoring/README.md)：Prometheus + Grafana 监控栈、看板与告警规则
- [scripts/README.md](scripts/README.md)：测试脚本用法（建表 / 冒烟 / 压测 / 超时验证）
- [docs/interview.md](docs/interview.md)：设计与面试讲解提纲
- [docs/DEPENDENCIES.md](docs/DEPENDENCIES.md)：依赖清单与用途
