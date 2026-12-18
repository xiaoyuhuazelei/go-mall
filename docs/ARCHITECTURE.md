# 商城后端架构与实现原理

> 本文是项目的**长期维护文档**：每新增一个功能模块，同步更新对应章节 + 文末的「变更记录」。
> 快速上手、命令速查见根目录 [README.md](../README.md)；面试讲法见 [interview.md](interview.md)。
>
> 最后更新：2026-12-17

## 1. 项目概览

一个用于面试展示的商城后端：用户 / 分类 / 商品（含多规格 SKU）/ 购物车 / 订单 / 收货地址 / 优惠券 / 收藏，覆盖**鉴权、分页、事务、
缓存一致性、SKU 级库存与防超卖、订单状态机、订单超时取消、优惠券并发领取与核销、收藏幂等与用户隔离、Prometheus/Grafana 可观测性**等后端高频考点。

设计取向：**正确性优先于炫技**。每个组件先回答"它能带来什么、会引入什么故障"，再决定要不要上。
典型例子：库存最终一致性方案本来可以用 Redis 预占 + 异步落库，最终选择 MySQL 条件更新 +
RocketMQ 延迟消息兜底，因为后者少一个"权威"、少一套对账。

## 2. 技术栈

| 组件 | 版本 | 用途 |
| --- | --- | --- |
| Go | 1.26 | 运行时 |
| Gin | v1.10 | HTTP 框架 |
| GORM | v1.25 | ORM（`gorm.io/driver/mysql` v1.5.7） |
| MySQL | 8.0 | 主存储，事务与行锁 |
| Redis | 7.x | 商品详情/列表缓存、分布式锁、版本号 |
| RocketMQ | 4.9.7 | 订单超时延迟消息（18 档固定延迟） |
| viper | v1.19 | yaml 配置 + 环境变量覆盖 |
| zap + lumberjack | v1.27 / v2.2 | 结构化日志与滚动切割 |
| golang-jwt/v5 | v5.3.1 | JWT（HS256） |
| bcrypt | x/crypto | 密码哈希 |
| client_golang | v1.25.0 | Prometheus 指标（自建 registry，不依赖全局注册表） |
| 管理后台 | Vue 3.4 / Vite 4 / Element Plus 2.8 | `admin/` 独立前端工程，生产 base 为 `/admin/`，构建产物由独立 Nginx 网关托管 |
| 用户商城前端 | Vue 3.4 / Vite 4 / Pinia / Vue Router / Axios | `mall-web/` 独立前端工程，生产 base 为 `/mall/`，自绘商城视觉，复用既有 C 端接口 |
| Nginx | 1.27 | 独立网关容器，统一提供 `/admin/`、`/mall/`、`/api/` 三个路径 |
| Prometheus / Grafana | v2.54.1 / 11.2.0 | Compose 监控栈：抓取 `/metrics`、自动加载数据源/看板与告警规则 |

## 3. 目录结构与职责

```text
cmd/api                 入口：加载配置 → 初始化依赖 → 启动 HTTP / 后台任务 → 优雅退出
config                  viper 加载、默认值、启动期校验
internal/model          GORM 实体（表结构、状态常量）
internal/dto            请求/响应结构体与 binding 校验；金额在此层做「分 ↔ 元」转换
internal/repository     数据访问接口 + GORM 实现（只写 SQL，不做业务判断）
internal/service        业务规则、事务边界、领域错误
internal/controller     HTTP 参数绑定、调用 service、统一响应封装
internal/middleware     request_id / 访问日志 / panic 恢复 / CORS / JWT 鉴权 / 账号状态与管理角色校验 / 限流 / 支付回调验签
internal/router         路由注册与 controller 注入
pkg/logger              zap 初始化与全局访问
pkg/errs                业务错误码、BizError、业务码 → HTTP 状态映射
pkg/response            统一响应体 {code,message,data,request_id}
pkg/database            GORM 初始化、Tx（事务上下文透传）、From（取事务连接）
pkg/cache               Redis 客户端、缓存策略、分布式锁、熔断
pkg/mq                  RocketMQ 生产者/消费者封装、延迟档位映射
pkg/stock               库存准入闸门：Redis 原子占位、释放、对账同步
pkg/idem                下单幂等键：Redis 抢占/回填/释放，MySQL 唯一索引兜底
pkg/ratelimit           接口限流：Redis 令牌桶（登录/注册按 IP、下单按用户）
pkg/pay                 支付回调签名：HMAC-SHA256 计算与校验（时间戳窗口）
pkg/metrics             Prometheus 指标：registry、collector、/metrics handler
pkg/ctxdata             从 gin.Context 取 user_id 等上下文值
pkg/utils               JWT、价格转换等工具
deploy                  docker-compose、初始化 SQL、RocketMQ 配置、Nginx 网关与 monitoring（Prometheus/Grafana）配置
scripts                 db-init / smoke / load / mq-test / idem-test / ratelimit-test / pay-test / address-test / coupon-test / favorite-test（TypeScript + ts-node）
admin                   Vue 3 + TypeScript + Element Plus 管理后台
mall-web                Vue 3 + TypeScript + Vite + Pinia 用户商城前端
```

## 4. 分层与依赖规则

依赖方向单向：`router → controller → service → repository → model`。

| 规则 | 原因 |
| --- | --- |
| `controller` 不出现 `gorm` / SQL | 数据访问只能通过 repository |
| `service` 不出现 `gin` | 业务逻辑可被 MQ 消费者、定时任务复用 |
| `repository` 不做业务判断 | 保持"给我条件、我给你数据"的纯数据层 |
| `pkg/*` 不 import `internal/*` | 基础设施层不反向依赖业务 |
| 金额一律用 `int64` 分 | 避免浮点误差；只在 DTO 层转成元字符串 |

## 5. 请求生命周期

```text
HTTP 请求
  → middleware：RequestID → AccessLog → Metrics → Recovery → CORS →（需登录时）Auth → RequireActiveUser/RequireAdmin
  → router 匹配
  → controller：Bind + Validate → 调 service → response.OK / response.Fail
  → service：业务校验 → 事务（database.Tx）→ repository
  → repository：GORM 查询（database.From 取当前事务连接）
  → 返回 model → controller 转 DTO（隐藏 password、金额转元）
```

- `Auth` 中间件解析 JWT，把 `user_id` 写进 `gin.Context`，controller 用 `ctxdata.UserID(c)` 取出；受保护接口再经 `RequireActiveUser` 查库确认账号仍启用；
- 所有响应都走 `response.OK/Fail`，保证 `{code,message,data,request_id}` 结构一致；
- `Recovery` 捕获 panic 转 500，并记录堆栈，避免进程被单个请求打挂。

## 6. 统一响应与错误码

```json
{ "code": 0, "message": "ok", "data": {}, "request_id": "..." }
```

错误码按段位划分（`pkg/errs`）：

| 段位 | 含义 | 示例 |
| --- | --- | --- |
| 1xxxx | 通用 | 10000 内部错误、10001 参数错误、10002 资源/路由不存在、10003 未登录、10004 无权限、10005 限流、10006 依赖未就绪（503） |
| 2xxxx | 用户 / 鉴权 | 20001 用户不存在、20002 用户名已存在、20003 密码错误、20004 token 失效 |
| 3xxxx | 分类 / 商品 / SKU | 30005 商品不存在、30006 价格非法、30007 库存非法、30008 分类层级超限、30009 SKU 不存在（404）、30010 SKU 停用（400）、30011 SKU 编码重复（409）、30012 SKU 规格重复（409） |
| 4xxxx | 购物车 / 订单 / 地址 / 优惠券 | 40001 购物车项不存在、40003 订单不存在、40004 库存不足、40005 已下架、40006 状态不允许、40007 购物车为空、40008 幂等请求处理中、40009 收货地址不存在、40010 优惠券不存在、40011 优惠券已领完、40012 重复领取、40013 优惠券不可用、40014 未达门槛 |
| 5xxxx | 支付回调 | 50001 验签失败（401）、50002 金额与订单不一致（400） |

业务码到 HTTP 状态的映射集中在 `errs.HTTPStatus`，例如：

- 40004 / 40005 → `400`
- 40006（重复取消、重复支付）→ `409`
- 20003 密码错误 → `401`

## 7. 数据模型与索引

| 表 | 关键字段 | 索引 / 约束 |
| --- | --- | --- |
| `users` | username、password(bcrypt)、email、status | `uk_username`、`uk_email`、`idx_deleted_at` |
| `categories` | parent_id、name、sort | 软删除；树形（最多 3 级、防环）；删除前校验子分类与商品 |
| `products` | price(分)、**stock**、**locked_stock**、**sales**、status | `idx_category_id`、`idx_status`；价格/库存为 SKU 聚合展示字段 |
| `product_skus` | product_id、sku_code、spec、price(分)、stock、locked_stock、sales、status、is_default | `uk_product_sku_code(product_id,sku_code)`、`uk_product_sku_spec(product_id,spec)`、`idx_product_status` |
| `cart_items` | user_id、product_id、sku_id、quantity | `uk_user_sku(user_id,sku_id)`（最左前缀即 user_id） |
| `orders` | order_no、user_id、total_amount、original_amount、discount_amount、user_coupon_id、coupon_title、status、paid_at | `uk_order_no`、`idx_user_status_created`、`idx_status_created` |
| `order_items` | order_id、product_id、sku_id、sku_code、sku_spec、**商品名与单价快照** | `idx_order_id` |
| `coupons` | title、amount(分)、min_order_amount(分)、total_stock、issued_count、start_at、end_at、status | `idx_claim_window(status,start_at,end_at)` |
| `user_coupons` | user_id、coupon_id、status、order_id、claimed_at、used_at | `uk_user_coupon(user_id,coupon_id)`、`idx_user_status`、`idx_coupon`、`idx_order` |
| `user_addresses` | user_id、收货人、手机号、省市区、详细地址、is_default | `idx_user_id`、`idx_user_default`；生成列 `default_user_id` 唯一索引保证每用户最多一个默认地址 |
| `user_favorites` | user_id、product_id、created_at | `uk_user_product(user_id,product_id)`、`idx_product` |

三个可以展开讲的点：

1. `cart_items` 只建 `(user_id, sku_id)` 唯一索引：「按用户查购物车」走最左前缀，再建 `idx_user_id` 是浪费；同一商品不同规格可分别加入购物车。
2. `orders` 两个联合索引服务两种查询：用户维度 `(user_id,status,created_at)`、系统维度 `(status,created_at)`（超时扫描）。
3. 默认地址不能靠事务「先清再设」保证唯一：空地址表并发创建仍可能产生两个默认，额外用生成列 `default_user_id` 上的唯一索引兜底；每用户最多 20 条由用户行锁串行化。

## 8. 核心实现

### 8.1 鉴权

- 注册：bcrypt 哈希后入库，响应不回传 password；
- 登录：校验密码 → 签发 JWT（自定义 `uid` claim，HS256，默认 24h）；
- 鉴权中间件：解析失败/过期 → 20004 → HTTP 401；受保护业务接口再经 `RequireActiveUser` 查库确认账号启用；
- 越权：订单/购物车查询一律带 `user_id` 条件，查不到就是 404，不泄露"存在但不属于你"。

### 8.2 商品缓存（`pkg/cache` + `internal/service/product.go`）

**详情缓存**：cache-aside + 逻辑过期。

```text
key:    mall:product:detail:{id}
value:  {"expire_at": <unix 秒>, "data": {...}}   ← 逻辑过期信封
物理 TTL: max(逻辑 TTL * 3, stale_retention)
```

详情缓存的数据包含完整 SKU 列表；C4.1 上线后旧的纯商品缓存没有 `skus` 字段，读到时按未命中回源，避免 C 端拿到无法选规格的详情。

读流程：

```text
GET key
 ├ 不存在       → 回源 DB → 写缓存 → MISS
 ├ 存在且未过期 → 直接返回 → HIT
 └ 存在但已过期 → 返回旧值 → STALE → 后台 singleflight 刷新
```

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant S as ProductService
    participant R as Redis
    participant DB as MySQL

    C->>S: GET /api/v1/products/{id}
    S->>R: GET mall:product:detail:{id}
    alt key 不存在
        R-->>S: nil
        S->>DB: SELECT * FROM products WHERE id=?
        alt 查到
            S->>R: SET 信封 EXP physicalTTL
            S-->>C: 200 · X-Cache: MISS
        else 查不到
            S->>R: SET "__NULL__" EXP null_ttl
            S-->>C: 404 · X-Cache: MISS
        end
    else key 存在且未逻辑过期
        R-->>S: {expire_at, data}
        S-->>C: 200 · X-Cache: HIT
    else key 存在但已逻辑过期
        R-->>S: {expire_at, data}（旧值）
        S-->>C: 200 · X-Cache: STALE
        S->>S: 触发后台刷新（见下图）
    end
```

**后台刷新**（STALE 之后的异步路径）：

```mermaid
sequenceDiagram
    autonumber
    participant S as ProductService
    participant SF as singleflight
    participant R as Redis
    participant DB as MySQL

    S->>S: refreshAsync(key, id)
    S->>S: allowRefresh(key)? 查退避表
    alt 仍在退避窗口
        S-->>S: 跳过本次刷新
    else 允许刷新
        S->>SF: DoChan(key)
        SF->>R: SET {key}:lock token NX EX lock_ttl
        alt 抢锁成功
            R-->>SF: OK
            SF->>R: GET {key}
            alt 其他实例已刷新且未过期
                R-->>SF: 新值
                SF-->>S: 直接复用，不再回源
            else 仍需回源
                SF->>DB: SELECT * FROM products WHERE id=?
                alt 查到
                    DB-->>SF: row
                    SF->>R: SET 信封 EXP physicalTTL
                    SF->>S: 成功 → 清除退避计数
                else 查不到（已删除）
                    SF->>R: DEL {key}
                    SF->>S: 记为失败 → 进入退避
                end
            end
            SF->>R: Lua 比对 token 后 DEL 锁
        else 抢锁失败
            R-->>SF: nil
            SF-->>S: 放弃，下一次读再试
        end
    end
```

> 刷新超时取 `lock_ttl × 2/3`（默认 5s → 约 3.3s），保证"锁到期前刷新一定结束"，
> 不会出现两个实例同时回源。失败后按 `min(1s × 2^(n-1), 30s)` + 50% 抖动退避。

关键设计：

| 问题 | 方案 |
| --- | --- |
| 缓存击穿 | Redis 分布式锁 `{key}:lock`（SETNX + TTL），拿不到锁就回源，避免无限等待 |
| 缓存穿透 | 查不到也写空值标记 `"__NULL__"`，TTL 30s（防恶意刷不存在的 id） |
| 缓存雪崩 | TTL 抖动：`TTL / jitter_ratio`（默认 5，即 20%），可配 0 关闭 |
| 刷新风暴 | `singleflight.DoChan` 合并同 key 刷新，带超时 `min(1s*2^(n-1),30s)` + 抖动退避 |
| 锁误删 | Lua 比较 value 后再 DEL |
| Redis 故障 | 熔断：连续失败 3 次 → 30s 内跳过缓存；半开时只放一个探测请求 |
| 列表缓存 | 版本号 `mall:ver:product:list`，商品写操作 INCR；列表 key 带版本 + 参数 hash |
| 脏读 | 所有商品写操作在**事务提交后**失效详情 key + 递增列表版本 |

`X-Cache` 响应头（详情与列表都有）：`MISS` / `HIT` / `STALE`，用于验证缓存行为。

**列表缓存**：没有逻辑过期，只用"版本号 + 短 TTL + singleflight"。

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant S as ProductService
    participant SF as singleflight
    participant R as Redis
    participant DB as MySQL

    C->>S: GET /api/v1/products?page=1&size=10
    S->>R: GET mall:ver:product:list
    alt 版本号不存在
        R-->>S: nil → 视为 0
    else 存在
        R-->>S: v
    end
    S->>S: 参数 hash → key = mall:product:list:{v}:{hash}
    S->>R: GET key
    alt 命中
        R-->>S: {items, total}
        S-->>C: 200 · X-Cache: HIT
    else 未命中
        S->>SF: DoChan(key)
        SF->>DB: SELECT ... LIMIT/OFFSET + COUNT
        DB-->>SF: rows, total
        SF->>R: SET key EXP list_ttl
        SF-->>S: payload
        S-->>C: 200 · X-Cache: MISS
    end

    Note over S,R: 商品创建/更新/上下架/删除、分类改名<br/>→ 事务提交后 INCR mall:ver:product:list<br/>版本号一变，所有旧 list key 自然失效
```

> 列表**不加分布式锁**：列表 key 数量多、重建便宜，用 singleflight 合并本进程的并发回源就够了；
> 详情 key 才值得上跨实例的分布式锁。这是刻意的不对称设计。

### 8.3 SKU 库存模型（`locked_stock`）

库存的权威粒度是 **SKU**（`product_skus`），每个 SKU 独立维护三个数，语义清晰且支持"先锁后付"：

| 字段 | 含义 |
| --- | --- |
| `stock` | 可售库存（C 端按 SKU 展示、下单扣减的目标） |
| `locked_stock` | 已锁定（待支付订单占用） |
| `sales` | 销量（**只有支付成功才累加**） |

`products.price / stock / locked_stock / sales` 保留为聚合展示字段，供商品列表、价格筛选/排序和旧客户端使用：
`price` = 启用 SKU 最低价，`stock` = 启用 SKU 可售库存之和，`locked_stock` / `sales` = 全部 SKU 汇总。
下单、取消、支付的同一事务内按增量维护聚合字段；后台编辑 SKU 后按最终 SKU 集合重算。

SKU 的三条条件 UPDATE，判断与修改在同一个原子操作里：

```sql
-- 下单：可售 → 锁定
UPDATE product_skus SET stock = stock - ?, locked_stock = locked_stock + ?
 WHERE id = ? AND status = 1 AND stock >= ?;

-- 支付：锁定 → 已售
UPDATE product_skus SET locked_stock = locked_stock - ?, sales = sales + ?
 WHERE id = ? AND locked_stock >= ?;

-- 取消 / 超时：锁定 → 可售
UPDATE product_skus SET stock = stock + ?, locked_stock = locked_stock - ?
 WHERE id = ? AND locked_stock >= ?;
```

- 返回 0 行：下单 = SKU 已停用或库存不足（商品是否上架由先锁商品行后检查）；取消/超时 = SKU 不存在或
  `locked_stock` 不足以覆盖本单，记日志后跳过该 SKU 但**照常取消订单**——不凭空回补可售库存（那是人为制造超卖），
  也不让一条脏数据把取消流程永久卡死（否则扫描每 5s 重试一次、MQ 消息进死信）；
- **固定加锁顺序**：下单先对本次结算的 `cart_items` 行加锁（同一购物车项只能被一笔订单消费），再按 `product_id` 升序锁 `products` 行、
  按 `sku_id` 升序锁 `product_skus` 行；后台改 SKU 遵守商品→SKU 顺序。这样订单与后台编辑、多个订单之间不会交叉死锁；
- 整个下单 = 「锁购物车行 + 锁商品行 + 锁 SKU 行 + 锁库存 + 写订单 + 写明细 + 维护商品聚合 + 删购物车」一个本地事务；
- 旧客户端兼容：创建商品不传 `skus` 时自动生成 `DEFAULT / 默认` SKU；不传 `skus` 的旧 price/stock 更新只作用于
  「恰好一个启用 SKU」的商品，多 SKU 商品必须传 `skus`；旧 `product_id` 加购落到默认/首个启用 SKU。

### 8.4 订单状态机

```text
pending(0) ──支付──▶ paid(1) ──管理员发货──▶ shipped(3) ──用户确认收货──▶ completed(4)
    │
    └──取消 / 超时──▶ canceled(2)
```

| 迁移 | 触发 | 接口 | 规则 |
| --- | --- | --- | --- |
| 0 → 1 | 用户模拟支付 / 网关回调 | `POST /orders/:id/pay`、`POST /payments/callback` | 只有待支付可支付，写 `paid_at`，锁定库存转销量 |
| 0 → 2 | 用户取消 / 超时任务 | `POST /orders/:id/cancel`、MQ 消费 | 只有待支付可取消，释放锁定库存，退回该单已核销的优惠券 |
| 1 → 3 | 管理员发货 | `POST /admin/orders/:id/ship` | 管理员组（Auth + RequireAdmin），只有已支付可发货 |
| 3 → 4 | 用户确认收货 | `POST /orders/:id/confirm` | 只能确认自己的订单，只有已发货可确认 |

- 状态迁移一律 CAS：`UPDATE orders SET status=? WHERE id=? AND user_id=? AND status=?`；
- 影响行数为 0 → `40006` / HTTP 409，天然防重复支付、重复取消、重复发货、重复确认收货；
- 发货不用单独 SQL：Service 用订单自己的 `user_id` 复用 `UpdateStatusCAS`（等价于按 id + status 迁移），管理员身份已在 `RequireAdmin` 校验；
- `canceled` / `completed` 是终态，没有反向迁移；退货/退款是另一条流程（未实现）；
- 取消/超时在订单状态 CAS 成功后，同一事务内把 `user_coupons` 从已使用退回未使用；支付后的券保持已使用，不随支付回调重复核销；
- 发货/收货只改 `status`，未单独记录 `shipped_at` / `completed_at`（`updated_at` 有变更时间）；真实场景应补时间戳与物流单号。

### 8.5 订单超时取消（RocketMQ + 扫表兜底）

主路径：下单事务提交后投递延迟消息，消费者拿到 `order_id` 调用 `CancelExpired`（与手动取消同一套 CAS）。

```text
事务提交 → SendDelay(order_id, level) ──▶ RocketMQ ──▶ 消费者 → CancelExpired
                                                  失败 → 重投（16 次后 DLQ）

兜底：定时扫描 status=0 AND created_at < now-timeout
      MQ 正常时按 scan_interval（演示 5s、代码默认 5m）；MQ 异常切到 scan_interval_degraded（10s）
```

延迟档位映射（4.9.7 只有固定档位，向上取整，只会晚到不会早到）：

```go
levels = [1s,5s,10s,30s,1m,2m,...,10m,20m,30m,1h,2h]
30m → level 16
```

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant S as OrderService
    participant MQ as RocketMQ
    participant W as Consumer
    participant DB as MySQL

    C->>S: POST /api/v1/orders
    S->>DB: BEGIN · 锁商品与 SKU 行 · 扣 SKU 库存 · 写订单/明细 · 删购物车 · COMMIT
    S->>MQ: SendDelay(order_id, level)
    Note over S,MQ: 发送失败只打 WARN，不阻塞下单，扫描兜底
    MQ-->>W: 到点投递（30m → level 16）
    W->>DB: UPDATE orders SET status=2 WHERE id=? AND status=0
    alt CAS 成功（真正取消）
        W->>DB: UPDATE product_skus SET stock=stock+?, locked_stock=locked_stock-?
        W->>S: 事务提交后失效商品缓存
    else CAS 失败（已支付 / 已被手动取消）
        W-->>MQ: 确认消费，幂等跳过
    end
```

要点：

| 场景 | 行为 |
| --- | --- |
| 投递失败 | 下单仍成功，打 WARN，`mqHealthy=false`，扫描切到降级频率 |
| 重复消费 | 状态 CAS 幂等，第二次 0 行影响直接确认成功 |
| 消息早到 | 校验 `created_at + timeout`，未到期则跳过交给扫表 |
| 订单已支付 | CAS 失败 → 直接确认，不会误释放库存 |
| 消费抛错 | 返回 error → RocketMQ 重投 → 进死信 |

### 8.6 库存准入闸门与对账（Phase 2）

MySQL 的条件 UPDATE 能保证不超卖，但在热点商品上，成千上万个"必然失败"的请求仍会打到数据库。
闸门的作用是**在 Redis 里先挡掉这些请求**，把数据库留给真正可能成功的下单。

边界先划清楚：

> **MySQL 是唯一权威，Redis 只是门槛。**
> 闸门的任何失败（Redis 挂了、key 没预热、脚本报错）都一律放行，由 MySQL 兜底裁决。
> 因此系统最坏退化成 Phase 1 的纯 MySQL 模式，而不是拒单。

两个 key：

| key | 类型 | 说明 |
| --- | --- | --- |
| `mall:stock:sku:avail:{sku_id}` | string | SKU 可售数量，对齐 `product_skus.stock` |
| `mall:stock:sku:reserve:{order_no}` | hash | 本单占用 `sku_id → qty`，TTL = `order.timeout + 10m` |

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant S as OrderService
    participant R as Redis
    participant DB as MySQL

    C->>S: POST /api/v1/orders
    S->>S: 生成 order_no（reserve key 要用）
    S->>R: Lua acquire（GET + DECRBY + HSET，原子）
    alt 返回 -1：明确库存不足
        R-->>S: -1
        S-->>C: 40004（完全不碰 MySQL）
    else 返回 -2 / 执行报错：未预热或 Redis 异常
        R-->>S: -2 / error
        Note over S: fail-open，记 WARN，继续下单
        S->>DB: 事务：按 SKU 锁库存 + 写订单 + 删购物车
    else 返回 0：占用成功
        R-->>S: 0
        S->>DB: 事务：按 SKU 锁库存 + 写订单 + 删购物车
        alt 事务失败（MySQL 判定库存不足 / 并发）
            S->>R: release 回滚令牌（幂等）
        end
    end
    Note over S,DB: 支付只改 MySQL（locked → sales）；取消/超时在提交后 release
```

Lua 的关键语义：

- **原子**：判定与扣减在同一个脚本里，不存在"查到有、扣的时候没了"；
- **`-2` 表示未预热**：key 不存在时不凭空判定"没库存"，而是跳过闸门——这保证了冷启动即可用；
- **release 幂等**：以 reserve hash 里的记录为准，没有记录就说明已释放过（或从未占用）；
- **avail key 缺失时不加库存**：只删 reserve，等对账按 MySQL 值写回，避免凭空调大可用量。

失败语义一览：

| 场景 | 行为 | 结果 |
| --- | --- | --- |
| Redis 不可用 / 脚本报错 | `Acquire` 返回 error，调用方放行 | 多打一次 DB，不少卖 |
| 闸门 key 未预热 | 返回 `-2`，跳过该 SKU | 首轮对账后自动预热 |
| 回滚失败 | WARN + 依赖 TTL + 对账 | 令牌过期或对账覆盖 |
| 事务提交前进程崩溃 | reserve 有 TTL，对账收敛 | 最多短暂少卖 |
| 运行中 Redis 重启 | key 全丢 → `-2` → 放行 | 退化为纯 MySQL |

**对账任务**（`internal/service/stock_reconcile.go`）：

```text
每 reconcile_interval 跑一页：
  SELECT s.id, s.stock, s.status, p.status, p.deleted_at
    FROM product_skus s LEFT JOIN products p ON p.id = s.product_id
   WHERE s.id > cursor ORDER BY s.id LIMIT batch
  MGET 这一页的 SKU avail key
  与 MySQL 比较：缺失或不等 → SET 为 product_skus.stock
  商品下架 / 商品软删 / SKU 停用 → DEL
  cursor = 本页最大 SKU id；空页则 cursor = 0（开始下一轮）
```

- 只写 Redis，不写 MySQL，方向单向收敛；
- 用 SKU id 游标而非 OFFSET，避免深分页；
- 启动即跑一轮，兼作预热。

验证方式：

| 步骤 | 预期 |
| --- | --- |
| `load.ts --concurrency 20 --stock 5` | 仍然只有 5 单成功、最终 `stock=0`（闸门 + MySQL 双保险） |
| `redis-cli GET mall:stock:sku:avail:<sku_id>` | 与 `product_skus.stock` 一致（上架商品且启用 SKU） |
| 停掉 Redis 再下单 | 下单成功，日志出现「库存闸门不可用，直接放行由 MySQL 裁决」 |
| `redis-cli SET mall:stock:sku:avail:<sku_id> 999` | 一个对账周期内被改回真实值 |
| 取消订单后 | `avail` 回补，reserve hash 里的字段被删除 |

已知取舍（面试可直接讲）：

1. **管理端改库存是覆盖语义**：`SET avail = 新值` 落盘前有毫秒级窗口，闸门按旧值（偏小）拒绝，属于少卖；
   若 SET 失败则一直偏小，直到下一轮对账。方向永远是少卖，不会超卖。
2. **闸门不参与支付**：支付只做 MySQL 的 `locked → sales`，Redis 的扣减在下单时就完成了，天然一致。
3. **令牌 TTL 必须大于订单超时**（配置校验强制），否则订单还没超时令牌先过期，对账会把可用量写大。

### 8.7 下单幂等键（Phase 3）

入口：`POST /api/v1/orders` 读取请求头 `Idempotency-Key`（客户端生成，一次「下单意图」重试用同一个值）。

**两层去重**（和闸门同一套哲学：Redis 挡重复，MySQL 定权威）：

| 层 | Key / 结构 | 作用 |
| --- | --- | --- |
| Redis | `mall:idem:order:{user_id}:{key}` | `SET NX EX idempotency_lock_ttl` 抢占，值为 `P:<token>`（token 每次请求唯一）；成功后覆盖为 `D:<订单号>`，`EX idempotency_ttl`（默认 24h） |
| MySQL | `orders.uk_user_idem(user_id, idempotency_key)` | Redis 宕机/过期/清库时的最后一道闸；`NULL` 不参与唯一，老客户端不受影响 |

**三种状态**

| Redis 状态 | 处理 |
| --- | --- |
| 抢到锁（值=`P:<token>`） | 正常下单，成功后 `Complete` 用自己的 token 把值改成 `D:<订单号>` |
| 值=`P:` 开头（处理中） | 返回 `409 / 40008 请求处理中，请稍后重试` |
| 值=`D:` 开头（已完成） | 按 `(user_id, key)` 回查订单，原样返回（幂等重放，200） |

**失败路径**

- 下单失败：`Abort` 删除占位符，客户端可立即重试；
- 并发穿透 Redis（宕机/过期）：插入时撞 `1062`，捕获后回查已有订单返回，不把数据库错误抛给客户端；
- Redis 整体不可用：`idem.New` 拿到 nil 或 `Begin` 报错 → **fail-open** 继续下单，只靠唯一索引兜底。

**为什么锁值要带 token**：如果所有请求都写同一个占位符（比如 `P`），后来者在比较「这锁是不是我的」时会误判——
它会把别人的锁当成自己的，于是绕过互斥去下单，失败后还可能把别人的进度删掉。token 让Begin/Complete/Abort
只对自己那一次请求生效，这是并发去重能成立的前提。

**取舍（面试主动说）**

1. 同 key 不同 payload 会返回首单结果，服务端不校验请求指纹（可在 Redis value 里加指纹扩展）；
2. 去重窗口 = `idempotency_ttl`（默认 24h），过期后同 key 会再下一单，这是契约边界；
3. Redis 只是优化：重复请求的常见路径不落库，极端情况下仍可能有一次 `1062` 回查，但**永远不会重复建单**。

验证脚本：`scripts/idem-test.ts`（并发 10 次同 key 只生成 1 单、重放同 id、非法 key 400）。

### 8.8 接口限流（Phase 4）

**要解决的问题**：登录接口会被撞库/暴力尝试；下单接口会被前端连点或脚本刷。限流不是业务规则，
而是「在进入业务之前把明显异常的流量挡掉」。

**实现**：Redis 令牌桶（Lua 原子执行），`pkg/ratelimit` + `middleware.RateLimit`。

| 接口 | 维度 | 默认参数 |
| --- | --- | --- |
| `POST /api/v1/auth/login` | 客户端 IP | `login_rate=5/s`，`login_burst=10` |
| `POST /api/v1/users` | 客户端 IP | `register_rate=5/s`，`register_burst=20` |
| `POST /api/v1/orders` | 用户 ID | `order_rate=20/s`，`order_burst=50` |

Lua 脚本一次完成「按时间补充令牌 → 判断 → 扣减 → 回写 TTL」，避免读-改-写竞态：

```lua
tokens = min(burst, tokens + (now - ts) / 1000 * rate)
if tokens >= 1 then tokens = tokens - 1; allowed = 1 end
```

**超限响应**：`429 / 10005 请求过于频繁`，带 `Retry-After: 1` 与 `X-RateLimit-Remaining`。

**fail-open**：Redis 不可用时 WARN 后放行——限流失效最多被刷一阵，不能因为限流把正常用户全拒了。
这和库存闸门是同一原则，只是方向相反：闸门失守只影响少卖，限流失守只影响抗压。

**为什么按用户而不是按 IP 限下单**：同一办公网/出口 IP 后面可能是很多正常用户，按 IP 会误伤；
下单一定带 token，用户维度最准。登录没有用户身份可言，只能按 IP。

**参数怎么定**：`burst` 决定瞬时容忍度。压测脚本 20 并发，所以 `order_burst` 必须 ≥ 20，
否则会看到「限流把压测挡住」的假故障。

指标：`mall_ratelimit_rejected_total{scope="login|register|order"}`。

### 8.9 分类树（Phase 5）

分类本身就是树（`categories.parent_id`，0 表示顶级），这一轮把它补完整：

| 能力 | 实现 |
| --- | --- |
| 创建子分类 | 父分类必须存在；层级不超过 3 级 |
| 移动分类 | `PUT /categories/:id` 支持 `parent_id`，传 0 移到顶级 |
| 防环 | 把 A 挂到 B 下前，沿 B 的祖先链往上走，遇到 A 就拒绝 |
| 层级校验 | 移动后 `新父层级 + 当前子树高度` 不能超过 3 级（不只看被移动节点本身） |
| 同层级重名 | 改名同时换父级时，按目标位置检查 |
| 树接口 | `GET /categories/tree` 返回嵌套结构，一次渲染 |

**为什么是 3 级而不是无限**：层级越深，前端渲染、商品筛选、运营维护都越难；3 级能覆盖
「大类 → 中类 → 小类」，再多基本是设计问题。放宽时改 `maxCategoryDepth` 一个常量。

**建树的两个细节**（`dto.NewCategoryTree`）：

1. 父节点缺失的「孤儿」提升为根，而不是整棵子树消失——脏数据下仍然能看到分类；
2. 用 `visited` 兜底，万一数据被外部改出环，也不会无限递归把进程拖死。

**为什么用邻接表而不是闭包表**：分类量小、读多写少、层级固定 3 层，邻接表最简单；
闭包表适合「任意深度的祖先查询」，这里属于过度设计。

`GET /categories` 仍返回扁平列表（字段不变，多了 `parent_id`），不影响已有调用方。

**下游联动**：`GET /products?category_id=` 现在会按树展开，自动包含该分类的所有子孙分类
（`ProductFilter.CategoryIDs`，SQL 用 `IN`）。分类量小、读多写少，每次全量取分类在内存里展开，
比递归 CTE 简单；列表缓存 key 里放的是展开后的 id 集合，分类树调整后 key 自动变化，
不需要额外的缓存失效逻辑。

### 8.10 权限模型（Phase 6）

之前只要登录就能建分类、改商品、翻用户列表，普通买家可以删商品，这是实打实的越权。补上最小可用的 RBAC：

| 角色 | 能做 | 路由 |
| --- | --- | --- |
| 游客 | 注册、登录、浏览 | `POST /users`、`POST /auth/login`、商品/分类只读 |
| 普通用户 | 购物车、订单、个人资料 | `authorized` 组（`Auth` + `RequireActiveUser`） |
| 管理员 | 分类/商品写操作、用户列表与详情 | `admin` 组（`Auth` + `RequireAdmin`） |

**角色/状态不放进 JWT，受保护请求查库确认**：账号被禁用或管理员被降权后，旧 token 在过期前仍能通过验签；
`RequireActiveUser` 和 `RequireAdmin` 每次查一次主键，换「禁用/降权立即生效」。这是有状态的取舍，
比把状态冻结在长期 token 里安全。

**管理员从哪里来**：注册接口永远只创建 `role=0`，没有任何自助提权入口；第一个管理员由运维
执行 SQL 授予（`deploy/sql/007_user_role.sql` 注释里有语句）。测试脚本用 `docker exec` 做同样的事。

**中间件顺序**：`Auth` 解析 token 写 `user_id` → `RequireActiveUser`（用户业务接口）或 `RequireAdmin`（管理接口）
按 `user_id` 查库确认账号状态/角色。拆开是为了复用验签，同时让「账号还能否交易」和「是否管理员」各管一件事。

**注册也限流**：`POST /users` 按 IP 令牌桶（默认 5/s、burst 20；burst 要能容纳 `load.ts` 初始化
N 个测试账号，脚本内部遇 429 会等待重试）。指标 `mall_ratelimit_rejected_total{scope="register"}`。

**已知边界**：只做了两种角色，没有权限点/租户；超管授予仍是 SQL 操作；管理后台已有用户列表/启停/角色接口，但没有独立权限点配置页。

### 8.11 支付网关回调（Phase 7，模拟网关）

真实支付是「客户端跳转 → 支付平台 → 平台异步回调商户」。本项目不接第三方，但把回调这一半按真实约束做全：

**接口**：`POST /api/v1/payments/callback`，不登录（网关没有用户身份），鉴权靠签名中间件。

**签名**（`pkg/pay`）：

```text
X-Pay-Timestamp: 10 位 unix 秒
X-Pay-Signature: hex(HMAC-SHA256(secret, timestamp + "." + rawBody))
```

- 必须对 **raw body** 验签：JSON 反序列化再序列化后字段顺序/空格都可能变，不能拿结构体回拼；
- 中间件读完 raw body 后用 `io.NopCloser(bytes.NewReader(raw))` 放回去，Controller 才能正常绑定；
- 时间戳进入签名并校验 `max_skew`（默认 5m），过期报文按重放拒绝；时间戳与 `now` 双向比较，容忍网关时钟略快；
- 签名比较用 `hmac.Equal`（常数时间），不自己写逐字节比较；报文上限 1 MiB，避免验签前被大包打爆内存；
- 失败返回 `401 / 50001`，中间件里的 `response.Fail` 自带 `AbortWithStatusJSON`，不会继续进入 Controller。

**回调处理**（`OrderService.HandlePaymentCallback`）：

| 情况 | 行为 |
| --- | --- |
| 金额与订单 `total_amount` 不一致 | `400 / 50002`，订单不变（金额先于状态校验） |
| 订单已支付 / 已发货 / 已完成（网关重试或延迟回调） | 直接返回 200，不重复确认库存 |
| 并发重复回调 | `MarkPaidByOrderNo` 的行级 CAS 只有一方 `affected=1`；输的一方回滚事务、用新读视图回查，已支付则同样返回 200 |
| 订单已取消 | `409 / 40006`，留给退款/人工流程（不静默吞掉） |
| 订单不存在 | `404 / 40003` |
| `status != SUCCESS` | 200 忽略（网关可能先发 FAILED 再发 SUCCESS） |

**为什么重复回调必须返回成功**：网关重试是常态，返回 4xx/5xx 会让它一直重试；订单已支付说明这件事已经做完了，
返回成功是最准确的答复。副作用（确认库存 `locked_stock → sales`、清缓存、`mall_order_paid_total`）
只在真正发生状态迁移的那一次执行。

**并发重复回调的隔离级别坑**：CAS 输掉的那一方在 `REPEATABLE READ` 事务里回查，快照可能仍看到「待支付」，
把合法重试误报成 `409`。所以输掉 CAS 时先回滚事务、在事务外用新读视图回查：已是已支付就返回 200。
时间轴上，UPDATE 会等赢得方提交后才返回 `affected=0`，所以这个回查能看到已支付。

**与 `POST /orders/:id/pay` 的关系**：后者是前端「模拟支付」按钮，校验订单归属；只有 `payment.mock_pay_enabled=true` 时才注册，生产环境启动校验强制关闭。回调面向网关，按 `order_no` 查订单、
不校验归属。两者复用同一个 `confirmStock`（CAS 在各自方法里），保证「已支付才能确认库存」且只确认一次。

**已知边界**：没有 `payments` 流水表、没有退款回调、没有对账任务；真实场景还应落 `trade_no`、做日终对账与重复支付检测。

### 8.12 收货地址簿（C1）

- 表 `user_addresses`：`user_id` 归属、收货人/手机、省市区、详细地址、`is_default`；所有查询与写入都带 `user_id` 条件，越权统一返回 `404 / 40009`，不暴露地址是否存在；
- 接口：`GET/POST /addresses`、`PUT/DELETE /addresses/:id`、`PATCH /addresses/:id/default`，全部需要登录；
- 规则：
  - 第一条地址自动默认；`is_default` 只表示「设为默认」的意图，编辑默认地址传 `false` 不会取消默认，避免出现无默认状态；
  - 设置默认在同一事务内先清旧默认（`is_default=0`）再设当前为 1；删除默认地址时，同一事务内把最近更新的一条提升为默认；
  - 所有写操作先对用户行加 `FOR UPDATE`，串行化同一用户的「数量上限检查」和「默认地址切换」；`013_user_address_default_unique.sql` 再用生成列 `default_user_id` 的唯一索引兜底，历史重复默认会先收敛；
  - 每用户最多 20 条；省市区可选，拼出的单行地址必须 ≤ 200 字（与 `orders.receiver_address` 对齐）；
- 下单：`POST /orders` 新增可选 `address_id`；传了就用当前用户的地址快照填充 `receiver_*`（请求里的 `receiver_*` 被忽略），不传沿用旧字段；两种都没给返回 `400 / 10001`；
- 快照 vs 外键：订单保存收货信息副本而不是 `address_id` 外键——地址可能被删除或修改，历史订单必须保留当时的信息，代价是少量冗余；
- 已知边界：没有省市区字典/行政区划校验、没有地址去重与导入，前端只提供简单表单。

### 8.13 优惠券（C2）

**范围**：只做满减券（`min_order_amount > amount > 0`）；不做分类限制、叠加、退款；后台只支持新建、列表、停发/恢复，不支持编辑/删除——已发出的券规则不可变，避免影响用户已领取的券。停发只阻止新领取，已领取的券在有效期内仍可使用。

**数据与迁移**（`deploy/sql/010_coupon.sql`，可重复执行）：

- `coupons`：`amount` / `min_order_amount` 以分存储，DTO 仍输出元字符串；`start_at` / `end_at` 同时是领取与使用时间窗；`status=0` 停发、`status=1` 启用；`issued_count` 为已领取数量；
- `user_coupons`：`uk_user_coupon(user_id, coupon_id)` 保证每人每券只能领一次；`status=0` 未使用、`status=1` 已使用；`order_id` / `used_at` 记录占用订单；
- `orders` 新增 `original_amount`、`discount_amount`、`user_coupon_id`、`coupon_title`；`total_amount` 仍是**实付金额**，支付回调金额核对口径不变；迁移会把老订单回填为 `original_amount = total_amount`、`discount_amount = 0`。

**领取并发**：先条件 UPDATE 原子占库存，再插入用户券，两步在同一个事务：

```sql
-- 启用 + 在领取窗口内 + 还有余量才 +1
UPDATE coupons
   SET issued_count = issued_count + 1
 WHERE id = ? AND status = 1
   AND start_at <= ? AND end_at >= ?
   AND issued_count < total_stock;

INSERT INTO user_coupons (user_id, coupon_id, status, claimed_at) VALUES (?, ?, 0, ?);
```

- 库存 UPDATE 影响 0 行：再读模板区分原因——不存在 `404 / 40010`，停发/未开始/已过期 `400 / 40013`，确实领完 `409 / 40011`；
- 重复领取由唯一键 `1062` 兜底，事务整体回滚，库存 UPDATE 不会留下“占位但没发券”的脏数据，返回 `409 / 40012`；
- 服务层不需要先 SELECT 再判断，`issued_count` 不会超发；领取接口返回成功即可，用户券 ID 由 `GET /coupons/mine` 再查。

**下单核销**：`POST /orders` 可选 `user_coupon_id`（用户券 ID，不是模板 ID）：

- 校验归属、未使用、有效期内、商品小计达到门槛；别人的券/不存在的券统一 `404 / 40010`，不泄露存在性；已使用/过期/未开始 `400 / 40013`，未达门槛 `400 / 40014`；
- 校验发生在订单事务内、库存锁定之后；先写订单（`total_amount = 小计 - discount`、`original_amount = 小计`、`discount_amount`、`coupon_title` 快照），再 CAS 核销：

```sql
UPDATE user_coupons
   SET status = 1, order_id = ?, used_at = ?
 WHERE id = ? AND user_id = ? AND status = 0;
```

- 影响 0 行 → `400 / 40013` 并回滚整单，库存、Redis 闸门令牌、购物车全部恢复；
- 并发用同一张券只可能有一单成功：先到的事务把 `status` 改成 1，后到的在 CAS 处 0 行（或在事务内读到已使用）；
- 幂等重放正常命中幂等记录时直接返回原订单，不重新解析/核销优惠券，因此不会二次扣券；幂等记录丢失后的兜底属于既有幂等链路的边界。

**取消/超时退回**：

- 手动取消与 `CancelExpired` 在订单状态 CAS 成功后，同一事务内执行：

```sql
UPDATE user_coupons
   SET status = 0, order_id = NULL, used_at = NULL
 WHERE order_id = ? AND status = 1;
```

- 与库存释放一样，只有赢得订单状态 CAS 的一方会执行，重复取消/超时竞争不会重复退回；
- 退回后的券只要还在 `[start_at, end_at]` 内即可再次使用；
- 支付后订单不再是待支付，不能取消，券保持已使用；当前不做支付后退款/退券。

**我的优惠券状态**：由查询时计算，不跑后台任务——`status=1` 为 `used`；否则 `now > end_at` 为 `expired`；其余为 `available`。`GET /coupons` 只返回启用且未过期的模板（含未开始，带当前用户 `claimed`），停发后模板不再出现在领券中心但已领取的券仍可使用；管理端 `GET /admin/coupons` 可查看全部并支持关键词/状态筛选。

**已知边界**：不支持分类/商品限制、叠加、指定用户发放、转赠、退款退券与过期任务；管理端不提供编辑/删除。验证脚本 `scripts/coupon-test.ts` 共 52 项，覆盖领取并发、门槛/归属/时间窗校验、订单金额、取消退回、支付后保持已使用、并发用券、停发语义与幂等重放。

### 8.14 用户收藏

**数据与迁移**（`deploy/sql/012_user_favorite.sql`，可重复执行）：

- `user_favorites`：`user_id` 归属、`product_id` 收藏商品、`created_at` 收藏时间；
- 唯一键 `uk_user_product(user_id, product_id)` 保证同一用户对同一商品最多一条记录，也作为并发重复收藏的最终兜底；
- 取消收藏直接物理删除；收藏表不保存商品名称/价格/库存快照，列表展示时读取商品当前信息。

**接口**（全部需要登录，`user_id` 从 JWT 上下文取，不接受客户端传入）：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/favorites?page=&size=` | 当前用户收藏分页，默认 `size=10`、上限 100 |
| POST | `/api/v1/favorites` | 请求体 `{ "product_id": 1 }`，幂等收藏 |
| GET | `/api/v1/favorites/:product_id/status` | 返回 `{ product_id, favorited }` |
| DELETE | `/api/v1/favorites/:product_id` | 幂等取消收藏 |

收藏列表项为 `{ id, product_id, product, created_at }`，其中 `product` 复用公开 `ProductResp`（名称、分类、价格、库存、销量、状态等当前值）。前端商品详情页只在登录后单独查询收藏状态，不把用户维度数据放进公共商品详情缓存。

**幂等与生命周期**：

- 收藏通过 GORM `OnConflict DoNothing` 写入，重复或并发请求都返回成功，唯一键保证只落一行；取消按 `(user_id, product_id)` 删除，不存在也返回成功；
- 新增收藏与状态查询先调用 `ProductRepository.Exists` 校验商品仍然存在（自动排除软删除），不存在返回 `404 / 30005`；取消收藏不校验商品，因此可以清理商品删除后遗留的收藏记录；
- 列表与总数通过 `JOIN products ... AND products.deleted_at IS NULL` 过滤软删除商品；已下架商品仍保留，前端用“已下架”标记提示，方便用户回来整理；
- 越权取消只匹配当前用户，不会影响其他用户的收藏；所有收藏列表查询都带 `user_id` 条件；
- 不缓存收藏列表：它是用户维度的短列表，缓存收益低且失效边界复杂；收藏操作也不触碰商品缓存或库存闸门。

**已知边界**：没有收藏数/热门排行、收藏夹分组、降价提醒和站内信；管理端不提供收藏统计；批量收藏/取消不在本轮范围内。验证脚本 `scripts/favorite-test.ts` 覆盖未登录、参数、重复与并发收藏、分页、跨用户隔离、取消/重新收藏以及软删除边界。

## 9. 配置体系

- 单一来源：`config/config.yaml`（gitignored，本地真实配置）；模板 `config.example.yaml`；
- 所有结构体配置 key 都在 `setDefaults` 注册并显式 `BindEnv`，支持 `MALL_` 前缀的环境变量覆盖；`AllowEmptyEnv` 允许 `MALL_LOG_FILENAME=""` 明确关闭文件日志；
- 启动期 `validate()` 兜底，配置非法直接失败，不允许"带病启动"（如 `lock_ttl < 2s`、`mq.delay_level > 18`）；
- 启动日志回显关键生效值（缓存 TTL、抖动、熔断、超时、扫描间隔），避免"改了没生效"。

## 10. 可观测性

### 10.1 日志

- zap JSON，`request_id` 贯穿中间件与业务日志；WARN/ERROR 带关键 id（order_id、product_id、sku_id、cache key）；
- 响应头：`X-Request-Id`、`X-Cache`；
- 启动日志：数据库/Redis/MQ 连接结果、缓存与超时参数、降级状态；
- 健康检查：`GET /healthz` 仅做 liveness；`GET /readyz` Ping MySQL，依赖不可用返回 503；
- 级别口径：2xx 访问日志记 debug、4xx 记 warn、5xx 记 error；扫表汇总只在真有取消/失败时记 info，
  单条超时取消与"消息早于预期"记 debug——聚合口径交给指标，不靠日志刷；
- 第三方 SDK：RocketMQ 客户端日志由 `mq.log_level` 单独控制（默认 `warn`），否则会持续输出
  `update offset to broker success` 这类心跳日志。

### 10.2 Prometheus 指标（`pkg/metrics`）

开关：`metrics.enabled`（默认关闭，`config.yaml` 里打开）；路径 `metrics.path`，默认 `/metrics`。

| 指标 | 类型 | 标签 | 说明 |
| --- | --- | --- | --- |
| `mall_http_requests_total` | Counter | `method`、`route`、`status` | 请求数 |
| `mall_http_request_duration_seconds` | Histogram | `method`、`route` | 请求耗时 |
| `mall_http_in_flight_requests` | Gauge | — | 当前并发 |
| `mall_cache_requests_total` | Counter | `cache`、`result` | 商品详情/列表的 hit/miss |
| `mall_orders_created_total` | Counter | `result` | `success` / `out_of_stock` / `error` |
| `mall_orders_canceled_total` | Counter | `trigger` | `user` / `timeout` |
| `mall_orders_paid_total` | Counter | — | 支付成功数 |
| `mall_stock_gate_decisions_total` | Counter | `op`、`decision` | 闸门裁决（allow/reject/fail_open/skip_unwarmed/released/no_token/avail_missing） |
| `mall_stock_gate_errors_total` | Counter | `op` | 闸门 Redis 失败次数 |
| `mall_stock_reconcile_fixed_total` | Counter | — | 对账修正的 key 数 |
| `mall_stock_reconcile_run_seconds` | Histogram | — | 单轮对账耗时 |
| `mall_stock_reconcile_last_success_timestamp` | Gauge | — | 最后一轮成功时间 |
| `mall_mq_messages_total` | Counter | `role`、`result` | 生产/消费成功失败数 |
| `mall_mq_consume_seconds` | Histogram | — | 超时消息处理耗时 |

设计要点：

1. **旁路**：`metrics.New(false)` 返回 nil，所有方法在 nil 接收者上空操作（`if m == nil { return }`），业务代码不需要判断开关；
2. **基数可控**：HTTP 的 `route` 取 `c.FullPath()`（路由模板），未匹配统一记 `unmatched`，否则 `/orders/1`、`/orders/2` 会把时间序列打爆；
3. **标签只放枚举**：`result`、`decision` 都是有限集合，不把订单号、商品 id 放进标签；
4. **一次性注册**：自建 `prometheus.Registry`，避免全局默认注册表在单测/多实例下重复注册 panic；同时附带 Go runtime 与 process collector；
5. **口径与业务一致**：`orders_created` 的 `out_of_stock` 对应业务码 40004，其它错误才记 `error`，避免把校验失败当故障。

常用查询（PromQL）：

```promql
# 缓存命中率
sum(rate(mall_cache_requests_total{result="hit"}[5m]))
  / sum(rate(mall_cache_requests_total[5m]))

# 下单成功率
sum(rate(mall_orders_created_total{result="success"}[5m]))
  / sum(rate(mall_orders_created_total[5m]))

# 闸门拦截率（越高说明 Redis 挡掉的无效请求越多）
sum(rate(mall_stock_gate_decisions_total{op="acquire",decision="reject"}[5m]))
  / sum(rate(mall_stock_gate_decisions_total{op="acquire"}[5m]))

# P99 接口耗时
histogram_quantile(0.99, sum by (route) (rate(mall_http_request_duration_seconds_bucket[5m])))

# 对账最近一次成功距今多久（>5m 说明对账卡住了）
time() - mall_stock_reconcile_last_success_timestamp
```

> `/metrics` 不鉴权，只适合内网/本地；对外部署时应放在独立端口或由网关限制来源。

### 10.3 Grafana 看板与告警（D1）

- Compose 增加 `prometheus` 与 `grafana`，端口只绑定 `127.0.0.1:9090` / `127.0.0.1:3000`，不暴露公网；
- `deploy/monitoring/prometheus/prometheus.yml` 同时抓取 `app1:8080/metrics`、`app2:8080/metrics`（15s），并加载 `alerts.yml`；
- Grafana 通过 `deploy/monitoring/grafana/provisioning/` 自动配置 Prometheus 数据源（uid `prometheus`）与 `Mall API Overview` 看板，不需要手工导入；
- 看板覆盖：存活实例、QPS、5xx 比例、P95 延迟、在途请求、下单结果、支付/取消、限流拒绝、缓存命中率、闸门裁决与 Redis 错误、对账（最近成功/修正数/耗时）、MQ 消费与消息速率；
- 7 条基础告警：实例不可达、5xx 比例 > 5%、P95 > 1s、下单错误 > 3 次/5m、闸门 Redis 错误 > 3 次/5m、对账超过 15m 未成功、MQ 出现错误；
- 告警规则由 Prometheus 计算，当前通过 `/alerts` 查看状态；**未接 Alertmanager**，因此不会发送邮件/Webhook。对账告警带 `last_success_timestamp > 0` 保护，避免冷启动误报；通知渠道与链路追踪仍是后续工作。

## 11. 事务

```go
database.Tx(ctx, db, func(txCtx context.Context) error {
    // repository 内部统一 database.From(txCtx, db) 取连接
})
```

- 事务句柄通过 context 透传，repository 不需要感知"是否在事务中"；
- 事务内禁止调用外部 IO（发消息、写缓存）：必须放到提交之后，否则消息可能先于数据可见；
- 新增写操作时，务必确认"是否需要在提交后失效缓存"。

## 12. 测试体系

| 脚本 / 命令 | 覆盖内容 | 耗时 |
| --- | --- | --- |
| `go test ./...` | 单元测试：幂等键、库存闸门、限流令牌桶（miniredis），分类树/子树展开、SKU 校验/聚合（`product_sku_test.go`）、支付回调签名、价格与延迟档位等纯函数 | 秒级 |
| `scripts/db-init.ts` | 幂等导入 SQL（可重复执行） | 秒级 |
| `scripts/smoke.ts` | 82 项端到端断言：鉴权/分页/缓存/购物车/订单/支付/发货/确认收货 | ~10s |
| `scripts/sku-test.ts` | 多规格 SKU：创建/唯一校验/默认规格、按 SKU 加购下单、取消释放、支付销量、停用可见性、旧接口兼容 | ~10s |
| `scripts/mq-test.ts` | 超时取消、幂等、支付不误取消 | ~2.5min |
| `scripts/load.ts` | 并发下单防超卖（N 并发抢 M 库存） | 秒级 |
| `scripts/idem-test.ts` | 幂等键：10 并发同 key 只出 1 单、库存只减 1、重放同 id | 秒级 |
| `scripts/ratelimit-test.ts` | 限流：登录按 IP、下单按用户，burst 之后 429 / 10005、`Retry-After`、`X-RateLimit-Remaining` | ~10s |
| `scripts/pay-test.ts` | 支付回调：错误签名/过期时间戳/篡改报文 401、金额不一致 400、重复回调幂等、已取消订单 409 | 秒级 |
| `scripts/address-test.ts` | 收货地址：CRUD、默认切换、越权 404、上限 20、用地址下单快照、删地址不影响历史订单 | 秒级 |
| `scripts/coupon-test.ts` | 优惠券：52 项断言，覆盖领取并发/重复领取、失效券与越权券、订单金额、取消退回、支付后已使用、并发用券、停发与幂等重放 | 秒级 |
| `scripts/favorite-test.ts` | 用户收藏：鉴权与参数、收藏/重复收藏幂等、并发唯一键、列表字段与已下架商品、分页、跨用户隔离、取消/重新收藏、软删除边界 | 秒级 |

### 12.1 CI 流水线（D2）

`.github/workflows/ci.yml` 分 4 个 job：

| job | 内容 |
| --- | --- |
| `go` | `gofmt -l .`、`go vet ./...`、`go build ./...`、`go test ./... -race -count=1` |
| `frontend` | 矩阵 `admin` / `mall-web`：Node 20、`npm ci`、`npm run typecheck`、`npm run build` |
| `scripts` | Node 20、`npm ci`、`npm run typecheck`；只做静态类型检查 |
| `compose` | `docker compose -f deploy/docker-compose.yml config --quiet`；`jq empty` 校验 Grafana 看板 JSON |

CI 不启动 MySQL/Redis/RocketMQ，因此不会运行端到端脚本；E2E 仍在本机按 `scripts/README.md` 执行。流水线使用 `permissions: contents: read`，并对同一 ref 的旧运行设置 `concurrency` 取消，避免重复推送时浪费 runner。

## 13. 部署

`deploy/docker-compose.yml` 包含：MySQL、Redis、RocketMQ namesrv + broker、两个 app 实例（验证跨进程缓存一致性）、管理后台与用户商城两个静态资源构建任务（`admin-build`、`mall-build`）、独立 Nginx 网关，以及 Prometheus + Grafana 监控栈。

| 服务 | 端口 | 备注 |
| --- | --- | --- |
| mysql | 3306 | 首次启动自动执行 `deploy/sql`（含 `008_admin_seed.sql` 演示管理员） |
| redis | 6379 | AOF 开启 |
| namesrv | 9876 | RocketMQ 注册中心 |
| broker | 10911 / 10909 | `broker.conf` 的 `brokerIP1` 决定客户端连哪个地址 |
| app1 / app2 | 8080 / 8081 | 共用 MySQL/Redis |
| admin-build | - | 一次性 Node 20 构建任务：生成 `admin/dist` 并写入 `admin-dist` 卷后退出 |
| mall-build | - | 一次性 Node 20 构建任务：生成 `mall-web/dist` 并写入 `mall-dist` 卷后退出 |
| nginx | 8088 | 独立网关：统一提供 `/admin/` 管理后台、`/mall/` 用户商城前端、`/api/` 后端三个路径；`/api/` 默认轮询 `app1` / `app2` |
| prometheus | 127.0.0.1:9090 | 抓取 `app1`/`app2` 的 `/metrics`，加载 `deploy/monitoring/prometheus/alerts.yml` |
| grafana | 127.0.0.1:3000 | 自动加载 Prometheus 数据源与 `Mall API Overview` 看板，默认 `admin / mall-grafana` |

两个坑（都已在 compose/README 注明）：

1. broker 用 `user: root` 运行——命名卷 `/home/rocketmq/store` 首次创建是 root 属主，默认用户无写权限时退出码 253 且 `docker logs` 为空（真实日志在 `/home/rocketmq/logs/rocketmqlogs/broker.log`）；
2. 容器内跑 app 时 `brokerIP1` 要改成 `host.docker.internal`；本机 `go run` 保持 `127.0.0.1`。

### 13.1 管理后台

`admin/` 是独立的 Vue 3 + TypeScript + Element Plus 工程，不参与 Go 模块构建；通过 HTTP 调用 C 端既有接口和新增的管理员读取接口。

- 页面：数据概览、商品、分类、订单、优惠券、用户；
- SKU 编辑：商品表单用表格维护 SKU 编码、规格、售价、库存、默认标记与启停，支持最多 20 个；商品列表显示默认规格/数量，订单详情展示 SKU 规格与编码快照；
- 管理员接口：`GET /api/v1/admin/dashboard`、`GET /api/v1/admin/products`、`GET /api/v1/admin/orders`、`GET /api/v1/admin/orders/:id`、`GET /api/v1/admin/coupons`、`POST /api/v1/admin/coupons`、`PATCH /api/v1/admin/coupons/:id/status`；用户状态与角色仍走 `PATCH /api/v1/users/:id/status`、`PATCH /api/v1/users/:id/role`；
- 权限：新增管理接口全部挂在管理员分组，`RequireAdmin` 每次请求查库校验 `role=1` 和用户状态；前端隐藏操作只是体验优化，不是安全边界；
- 防护：管理员不能禁用自己，也不能取消自己的管理员角色；
- 开发：Vite 把 `/api` 代理到本地后端，开发服务器保持根路径；生产：管理后台只负责构建静态资源（base 为 `/admin/`），由 Compose 的 `admin-build` 写入 `admin-dist` 卷，独立 `nginx` 网关托管并代理 API（见 13.3）；
- 会话：JWT 存 `localStorage`，401 自动清理并跳转登录页；路由守卫刷新时重新拉取 profile 校验角色；
- 演示管理员：`deploy/sql/008_admin_seed.sql` 创建 `admin / Admin@123456`，生产环境请删除或首次登录后改密。

### 13.2 用户商城前端

`mall-web/` 是独立的 Vue 3 + TypeScript + Vite + Pinia + Vue Router + Axios 工程，不参与 Go 模块构建；调用后端 C 端接口，地址、优惠券、收藏等能力已补齐，修改个人资料等能力仍未实现。详细说明见 [mall-web/README.md](../mall-web/README.md)。

- 页面：首页、全部商品（分类/搜索/价格/排序/分页）、商品详情、购物车、确认订单、优惠券、我的收藏、订单列表/详情、收货地址管理、登录注册、个人中心；
- SKU 选择：商品详情按启用 SKU 展示规格按钮，切换后价格/库存/销量同步变化，加购与立即购买传 `sku_id`；购物车、结算页、订单详情显示 SKU 规格，订单明细项以 `sku_id + order_item.id` 作为稳定 key；
- 收藏：已登录用户在商品详情页看到“收藏/已收藏”按钮，收藏状态单独查询，不放进公共详情缓存；`/favorites` 分页展示商品当前信息，已下架商品带标记，可直接取消收藏；
- 接口：商品与分类为公开接口；购物车、订单、地址、优惠券、收藏、个人资料需要登录；下单支持 `Idempotency-Key`，网络失败重试时前端复用同一 key；结算页可选 `user_coupon_id`，优惠券页支持领券中心/我的优惠券；
- 订单列表接口暂不返回商品明细，因此列表展示订单号、状态、金额与收货信息；商品明细在 `GET /orders/:id` 的详情页展示；
- 视觉：奶油底色 + 朱红/琥珀点缀、衬线标题、自绘商品封面占位图、移动优先底部导航；不使用 Element Plus，避免与管理后台共用外观；
- 开发：Vite 端口 `5174`，开发服务器使用根路径，`/api` 代理到 `127.0.0.1:8080`；本地 `start-dev` 脚本只让当前进程使用 nvm 的 Node 22.10.0；
- 生产：`mall-build` 使用 Node 20 构建 `mall-web/dist`（base=`/mall/`）写入 `mall-dist` 卷后退出，独立 `nginx` 只读挂载到 `/usr/share/nginx/html/mall`；
- 会话：JWT 存 `localStorage`，401 清理会话并带着当前地址回到登录页；结算优先选择地址簿，`sessionStorage` 只保存手动填写的结算草稿。

### 13.3 Nginx 网关

Nginx 不再打进 `admin` 或 `mall-web` 镜像，而是作为独立的 `nginx:1.27-alpine` 容器运行，配置在 `deploy/nginx/nginx.conf`。

- 静态资源：`admin-build` 与 `mall-build` 分别使用 Node 20 构建 `admin/dist`（base=`/admin/`）、`mall-web/dist`（base=`/mall/`）并写入 `admin-dist`、`mall-dist` 命名卷后退出，`nginx` 只读挂载到 `/usr/share/nginx/html/admin` 与 `/usr/share/nginx/html/mall`；
- 三路径：`/admin/` 托管管理后台，`/mall/` 托管用户商城前端，`/api/` 通过 upstream `mall_api` 默认轮询 `app1:8080` / `app2:8080`；根路径 `/` 302 到 `/mall/`；
- 配置：`deploy/nginx/nginx.conf` 挂载到 `/etc/nginx/conf.d/default.conf`，替换后执行 `nginx -t` + `nginx -s reload` 即可生效；
- 生产：建议只暴露网关端口，移除 app 实例的宿主机端口映射或限制来源；网关只透传 CORS，后端当前 CORS 仍为开发期放开全部来源；
- 外部 API 基址：`http://<gateway-host>:8088/api/v1`。

## 14. 已知边界与路线图

| 项 | 现状 | 计划 |
| --- | --- | --- |
| 库存高并发 | Redis 准入闸门 + MySQL 条件更新，闸门故障自动 fail-open | 已落地（2026-12-14）；后续可按 SKU 做热点分级 |
| 多规格 SKU | `product_skus` 独立价格/库存/销量，购物车/订单/闸门/对账均按 `sku_id`；管理后台 SKU 表格与商城规格选择器已接入 | C4.1 后端与 C4.2 前端已完成（2026-12-16），新增 `sku-test.ts`；后续可扩展规格模板/矩阵 |
| 消息可靠性 | MQ 只做加速，失败降级扫表 | 可加本地消息表保证"必达"，当前不需要 |
| 幂等 | 订单 CAS + `Idempotency-Key`（Redis 抢占 + 唯一索引兜底） | 支付回调已补签名/时间窗/状态 CAS；取消靠 CAS 天然幂等 |
| 用户通知 | 超时取消不发通知 | 后续可加站内信/MQ 事件 |
| 监控 | Prometheus 指标 + Grafana 看板 + 7 条告警规则已落地（HTTP/缓存/订单/闸门/对账/MQ） | 已落地（2026-12-16）；后续接 Alertmanager 通知与链路追踪 |
| CI | Go 检查/单测、前端矩阵 typecheck+build、脚本类型检查、Compose 配置校验 | 已落地（2026-12-16）；依赖外部服务的 E2E 仍本地执行 |
| 分类 | 树形（邻接表 + 3 级上限 + 防环），商品支持按父分类筛选（含子分类） | 已落地（2026-12-15）；可按需支持多级分类导航 |
| 支付 | 模拟支付 + 模拟网关回调（HMAC 验签、时间戳防重放、金额核对、重复回调幂等） | 已落地（2026-12-15）；真实场景需支付流水表、退款回调与日终对账 |
| 用户收藏 | `user_favorites` 唯一键保证用户/商品单条收藏，幂等收藏/取消、分页列表、详情页状态和收藏夹页已接入 | 已落地（2026-12-16），新增 `favorite-test.ts`；后续可扩展收藏数/分组/降价提醒 |
| 用户商城 | 已覆盖浏览/搜索/购物车/结算/地址簿/优惠券/收藏/订单/账号；个人资料编辑及支付后退款未实现 | 如需资料编辑/退款售后，先补后端接口与流程 |
| 权限 | 用户 / 管理员两级，管理接口实时查库校验，注册只产生普通用户 | 已落地（2026-12-15）；管理后台已覆盖商品/分类/订单/优惠券/用户，可继续扩展细粒度权限点 |
| 优惠券 | 满减券领取/核销/取消退回，每人每券限领 1 张，停发只阻止新领取 | 已落地（2026-12-15）；不做叠加/分类限制/支付后退款退券/过期任务 |

## 15. 变更记录

| 日期 | 模块 | 变更 |
| --- | --- | --- |
| 2026-12-11 | 库存 | 下单从"直接扣减"改为「可售 / 锁定 / 已售」三态，`sales` 仅在支付时累加 |
| 2026-12-11 | 订单 | 新增超时自动取消（扫表），补 `idx_status_created` |
| 2026-12-11 | MQ | 接入 RocketMQ 4.9.7 延迟消息作为主路径，扫表降级为兜底并动态调频 |
| 2026-12-11 | 脚本 | 新增 `mq-test.ts` 自动化验证超时取消链路 |
| 2026-12-11 | 文档 | 补充缓存读/后台刷新/列表版本、超时取消的 Mermaid 时序图 |
| 2026-12-14 | 库存 | 新增 Redis 准入闸门（fail-open）与 id 游标对账，写路径同步 + 取消释放 |
| 2026-12-14 | 订单 | 取消时释放库存改为尽力而为：商品已删除/锁定数不一致不再阻塞取消，且不凭空回补库存 |
| 2026-12-14 | 可观测性 | 接入 Prometheus：HTTP、缓存命中、订单结果、闸门裁决、对账收敛、MQ 收发共 12 类指标 |
| 2026-12-14 | 日志 | RocketMQ SDK 日志默认 warn（屏蔽心跳类 info）；2xx 访问日志、单条超时取消降到 debug |
| 2026-12-14 | 订单 | 新增 `Idempotency-Key` 下单幂等：Redis 抢占 + `uk_user_idem` 唯一索引兜底，重复请求返回同一订单 |
| 2026-12-14 | 工程化 | miniredis 单元测试（幂等键 6 例、库存闸门 4 例）、GitHub Actions CI、MIT License |
| 2026-12-14 | 安全 | 登录/下单接口限流：Redis 令牌桶，`429` + `Retry-After`，Redis 不可用 fail-open |
| 2026-12-15 | 分类 | 分类树：移动父级、防环、3 级上限、同层级重名校验，新增 `GET /categories/tree` |
| 2026-12-15 | 商品 | 按父分类筛选商品自动包含子分类（`category_id IN (...)`），缓存 key 随展开结果变化 |
| 2026-12-15 | 安全 | 权限收口：用户加 `role`（0 用户/1 管理员），`RequireAdmin` 实时查库校验；分类/商品写接口与用户列表移入管理员组；注册接口按 IP 限流 |
| 2026-12-15 | 管理后台 | 新增 `admin/` Vue 3 后台与管理员接口：仪表盘、商品/订单全量查询、用户状态/角色管理；新增 `008_admin_seed.sql` 演示管理员 |
| 2026-12-15 | 部署 | Compose 增加 `admin` 服务与 nginx 反向代理；Dockerfile 的 Go 版本同步为 `1.26` |
| 2026-12-15 | 部署 | 将 Nginx 从 admin 容器拆为独立网关；admin 只做静态资源构建（admin-build + admin-dist 卷），管理后台与用户商城客户端共用 `/api/` 入口 |
| 2026-12-15 | 部署 | Nginx 网关统一三路径：`/admin/` 管理后台、`/mall/` 用户商城前端（后续由 `mall-web` 替换）、`/api/` 后端；管理后台生产构建 base 调整为 `/admin/` |
| 2026-12-15 | 部署 | `/api/` 改为 upstream `mall_api`，默认轮询 `app1` / `app2`；Nginx 依赖两个后端实例已启动 |
| 2026-12-15 | 用户商城 | 新增 `mall-web/`：首页、分类搜索、商品详情、购物车、结算下单、订单、登录注册与个人中心；自定义奶油/朱红商城视觉，复用既有 C 端接口 |
| 2026-12-15 | 部署 | 新增一次性 `mall-build`（Node 20，base=`/mall/`）与 `mall-dist` 卷；Nginx 同时等待 `admin-build`、`mall-build`，移除 `/mall/` 占位挂载 |
| 2026-12-15 | 支付 | 新增模拟支付网关回调 `POST /payments/callback`：HMAC-SHA256 验签 + 时间戳防重放 + 金额核对，重复/并发回调幂等，`pkg/pay` 单元测试与 `pay-test.ts` |
| 2026-12-15 | 订单 | 状态机补全为 0→1→3→4：新增管理员发货 `POST /admin/orders/:id/ship` 与用户确认收货 `POST /orders/:id/confirm`，全部 CAS；管理后台订单页加发货按钮，用户商城加确认收货与状态筛选/徽标，仪表盘统计与销售额纳入已发货/已完成 |
| 2026-12-15 | 地址簿 | 新增 `user_addresses`（`009_user_address.sql`）与地址 CRUD/默认切换接口；下单支持可选 `address_id` 生成收货快照；mall-web 增加地址管理页与结算地址选择；新增 `address-test.ts`（24 项） |
| 2026-12-15 | 优惠券 | 新增 `coupons` / `user_coupons`（`010_coupon.sql`）与订单优惠字段；满减券领取（并发限量/每人一张）、下单核销、取消/超时退回；管理端创建/列表/停发，mall-web 领券中心/我的优惠券/结算选券；新增 `coupon-test.ts`（52 项） |
| 2026-12-16 | 监控 | Compose 增加 Prometheus + Grafana（仅绑定 127.0.0.1）；新增抓取配置、7 条基础告警规则、自动 provisioning 与 `Mall API Overview` 看板；补充 `deploy/monitoring/README.md` |
| 2026-12-16 | CI | 流水线拆为 Go / frontend 矩阵 / scripts / compose 四个 job；前端增加 Node 20 的 typecheck+build，脚本增加类型检查，Compose 增加配置校验与 Grafana 看板 JSON 校验 |
| 2026-12-16 | SKU | 新增 `product_skus`（`011_product_sku.sql`）与 SKU 级价格/库存/销量；购物车、订单、库存闸门与对账改用 `sku_id`，商品价格/库存保留为聚合字段；兼容旧 `price`/`stock` 与 `product_id` 加购；新增 `sku-test.ts` |
| 2026-12-16 | SKU 前端 | 管理后台商品表单改为 SKU 表格（编码/规格/售价/库存/默认/启停，最多 20 个），商品列表显示规格摘要，订单详情显示 SKU 快照；mall-web 商品详情增加规格选择器，购物车/结算/订单展示 SKU 规格，订单项 key 改为 `sku_id + order_item.id` |
| 2026-12-16 | 用户收藏 | 新增 `user_favorites`（`012_user_favorite.sql`）与收藏列表/收藏/取消/状态接口：唯一键保证幂等，按用户隔离；列表读取当前商品并过滤软删除、保留已下架；mall-web 商品详情增加收藏按钮，新增我的收藏页与个人中心入口；新增 `favorite-test.ts` |
| 2026-12-17 | 安全/并发 | 受保护接口增加 `RequireActiveUser`，禁用用户旧 token 立即失效；登录失败映射 401；可信代理显式配置 + Nginx 覆盖 XFF；模拟支付接口独立开关，生产强制关闭；购物车/地址簿加用户行锁，下单锁购物车并校验删除行数；地址默认唯一生成列约束（`013_user_address_default_unique.sql`） |

## 16. 新增功能时的更新清单

1. 本文对应章节（数据模型 → 实现 → 配置）；
2. 文末「变更记录」加一行；
3. 根 README 的接口表 / 命令速查（如果新增接口或脚本）；
4. 新配置项同时改 `config/config.go` 默认值 + 两个 yaml + `README` 配置覆盖示例；
5. 新增表/字段同时改 `deploy/sql`（新环境）+ 新增幂等迁移文件（存量环境）；
6. 能自动化的验证写进 `scripts/`，并在本文第 12 节登记；
7. 新增业务动作时同步补指标（`pkg/metrics` + 第 10.2 节的表）。
