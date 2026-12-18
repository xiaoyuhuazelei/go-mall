# 面试讲解提纲

> 这份文档不是功能清单，而是按「为什么这么设计」组织，方便你在面试时按需取用。
> 建议先看第 1、3 节（架构与难点），这两块最容易被追问。

---

## 一句话介绍

> 一个用 Go + Gin + GORM 实现的商城后端，覆盖 用户/鉴权 → 分类 → 商品（多规格 SKU） → 购物车 → 地址簿/优惠券/下单 → 支付/发货/确认收货/取消 的主链路，
> 强调分层边界、事务一致性和库存并发安全，配有 Prometheus/Grafana 监控看板，以及冒烟、多规格 SKU、优惠券、支付回调、地址等端到端断言和并发防超卖验证脚本。

---

## 1. 架构与分层

```text
cmd/api            入口：加载配置 → 初始化日志/DB → 手动装配 → 启动 → 优雅退出
config             viper 读 yaml + BindEnv，启动即校验，不合法直接退出
internal/router    路由表 + 中间件挂载
internal/controller 参数绑定(JSON/URI/Query)、调用 service、统一响应
internal/service   业务规则、事务边界、领域错误
internal/repository 纯数据访问，接口 + GORM 实现
internal/model     GORM 实体，只有字段和 TableName
internal/dto       请求/响应结构 + binding 校验 + 实体转响应
pkg                logger / errs / response / database / ctxdata / utils
```

依赖方向单向：

```text
router → controller → service → repository → model
```

三条硬约束（README 里也写了，面试可以直接说）：

1. **controller 不出现 `gorm`，service 不出现 `gin`** —— 越层一眼就能查出来，review 成本低。
2. **repository 只返回底层错误**（如 `gorm.ErrRecordNotFound`），业务语义由 service 翻译成 `BizError`。
3. **`pkg/*` 不 import `internal/*`** —— 基础能力不反向依赖业务。

### 事务是怎么穿透分层的

这是分层项目最容易做丑的地方。常见写法是 repository 方法都带一个 `tx *gorm.DB` 参数，一路往下传，签名很快失控。

这里用 **ctx 传递事务连接**：

```go
// service 只关心 ctx
database.Tx(ctx, s.db, func(txCtx context.Context) error {
    // 下游 repository 全部自动复用同一个事务
    s.skus.LockStock(txCtx, ...)
})

// repository 统一从 ctx 取连接
func From(ctx context.Context, db *gorm.DB) *gorm.DB {
    if tx, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
        return tx.WithContext(ctx)
    }
    return db.WithContext(ctx)
}
```

好处：service 只管「开事务」，repository 完全不知道事务存在，签名不变。

---

## 2. 关键设计决策

| 决策 | 做法 | 理由 / 可展开点 |
| --- | --- | --- |
| 金额 | 数据库 `BIGINT` 存「分」，DTO 用字符串元 | 浮点算钱有精度问题；字符串对外不丢精度；面试常问 |
| 订单明细 | 下单时写 `product_name` / `sku_code` / `sku_spec` / `price` 快照 | 商品改名、调价或删 SKU 后，历史订单不能变 |
| 多规格 SKU | `product_skus` 独立价格/库存/销量；`products` 的价格/库存是聚合展示字段 | SKU 才是库存与下单的最小单位；商品列表筛选和旧客户端继续用聚合值，不用每次聚合子查询 |
| 优惠券 | 用户券唯一索引 + 条件 UPDATE 占库存 + 订单内 CAS 核销 | 领取不超发、每人每券一张、同一张券并发使用只有一单成功；取消/超时退回 |
| 错误处理 | `BizError{Code, Message, Err}`，`Err` 只进日志 | 对外文案稳定可测，对内保留堆栈与根因 |
| 错误码 | 按段位：1xxxx 通用 / 2xxxx 用户 / 3xxxx 商品 / 4xxxx 订单 / 5xxxx 支付回调 | 前端可按段位做统一处理，新增模块不冲突 |
| 响应 | `{code, message, data, request_id}` | request_id 同时出现在响应与日志，方便用户报障定位 |
| 配置 | viper + 默认值 + 启动校验 + BindEnv | 缺配置直接启动失败，不带病运行 |
| 日志 | zap + lumberjack，GORM 日志也接 zap | 一套格式、一套级别，避免"两套日志" |
| 鉴权 | JWT HS256；`Auth` 只验签，`RequireActiveUser` / `RequireAdmin` 再查库确认状态与角色 | 不能把角色/状态写死进 JWT，否则禁用或降权后旧 token 仍能越权；用一次主键查询换立即生效 |
| 密码 | bcrypt（cost 10） | 自带 salt，慢哈希抗爆破 |
| 软删除 | `gorm.DeletedAt` | 商品被删后订单仍能引用 |
| 分页 | 统一 `PageReq.Normalize()`，size 上限 100 | 防止 `size=100000` 打穿数据库 |
| 排序 | 服务端白名单映射，不拼接用户输入 | 杜绝 ORDER BY 注入 |
| 搜索 | `LIKE %kw%` | 已知取舍：索引失效；量大再上全文索引/ES |

---

## 3. 四个值得展开讲的难点

### 难点一：库存超卖（最有含金量）

**错误做法**：

```go
// 先查后改，两个并发请求会同时读到 stock=1
product, _ := repo.GetByID(id)
if product.Stock >= qty {
    product.Stock -= qty
    repo.Update(product)
}
```

**正确做法**：把"判断"和"扣减"压成一条原子 UPDATE，并把「可售库存」和「锁定库存」分开；多规格下以 SKU 为库存权威。

```sql
-- 下单：可售 → 锁定（商品是否上架由先锁商品行后检查）
UPDATE product_skus
   SET stock = stock - ?, locked_stock = locked_stock + ?
 WHERE id = ? AND status = 1 AND stock >= ?;

-- 支付成功：锁定 → 已售
UPDATE product_skus
   SET locked_stock = locked_stock - ?, sales = sales + ?
 WHERE id = ? AND locked_stock >= ?;

-- 取消 / 超时未支付：锁定 → 可售
UPDATE product_skus
   SET stock = stock + ?, locked_stock = locked_stock - ?
 WHERE id = ? AND locked_stock >= ?;
```

`RowsAffected == 0` 的含义分三种：

- 下单：SKU 已停用或库存不足 → `30010` / `40004`；商品下架由锁商品行后的状态检查返回 `40005`；
- 支付：锁定数量不足 → 数据被外部改动，回滚并打 ERROR（正常不会发生）；
- 取消：锁定数量不足 → 跳过该 SKU、订单仍可取消，不凭空回补库存。

`products.price / stock / locked_stock / sales` 保留为聚合：最低启用 SKU 价、启用 SKU 库存之和、全部 SKU 锁定/销量之和。订单事务按增量维护，后台改 SKU 后按最终列表重算，保证列表筛选和旧接口不断。库存扣减仍以 SKU 行为权威。

**为什么安全**：InnoDB 对这条 UPDATE 加行锁，判断和扣减在同一个原子操作里，不存在"两个事务都判断通过"的窗口；`locked_stock >= ?` 让重复释放变成 0 行影响。

**为什么要拆 `locked_stock`**：

- 可售库存 `stock` 真实反映"现在能买多少"，C 端展示不会因为未支付订单而虚少；
- 销量 `sales` 只在支付成功时累加，语义准确（下单不等于卖出）；
- 超时取消只需要"释放锁定"，不必判断这单是否支付过——订单状态 CAS 已经保证互斥。

**验证方式**（面试可以直接说这个）：

- `scripts/load.ts --concurrency 20 --stock 5`
- 20 个用户各加购 1 件，20 个请求同时下单
- 结论：**成功 5 单、库存不足 15 单、最终 `stock=0`、`locked_stock=5`**，不会出现负数

### 难点二：事务与死锁

下单要同时做「锁库存 + 写订单 + 写明细 + 删购物车」，任何一步失败都要整体回滚，所以整段包在 `database.Tx` 里。

一个容易忽略的点：**加锁顺序**。如果订单 A 先锁商品 1 再锁商品 2，订单 B 反过来，就会互相等待形成死锁。当前下单事务先对本次结算的购物车行做 `SELECT ... FOR UPDATE`（同一购物车项只能被一笔订单消费），再按 `product_id` 升序锁商品行、按 `sku_id` 升序锁 SKU 行；后台编辑 SKU 也遵守商品→SKU 的顺序，订单取消/支付复用同一顺序。

### 难点三：订单状态机（CAS）

取消和支付都不能"先查状态再更新"，否则并发下会重复执行（比如重复回补库存）。

```sql
-- 取消：只有待支付才能取消
UPDATE orders SET status = 2 WHERE id = ? AND user_id = ? AND status = 0

-- 支付：只有待支付才能支付
UPDATE orders SET status = 1, paid_at = ? WHERE id = ? AND user_id = ? AND status = 0

-- 管理员发货：只有已支付才能发货（id 定位 + 状态条件）
UPDATE orders SET status = 3 WHERE id = ? AND status = 1

-- 用户确认收货：只有已发货、且是自己的订单才能确认
UPDATE orders SET status = 4 WHERE id = ? AND user_id = ? AND status = 3
```

`RowsAffected == 0` → 返回 `40006`。好处：**回补库存只会执行一次**，天然幂等；发货/确认收货同理，重复点击不会跳状态，
越权确认别人的订单会被 `user_id` 条件挡掉（返回 404，不暴露订单存在性）。管理员发货没有「归属」概念，
Service 用订单自己的 `user_id` 复用同一段 CAS SQL，管理员身份由 `RequireAdmin` 保证。

### 难点四：多规格 SKU 与兼容旧接口（C4）

**为什么拆表**：价格、库存、销量都按规格不同，不能塞在商品行里。`product_skus` 保存 `sku_code`、`spec`、`price`、`stock`、`locked_stock`、`sales`、`status`、`is_default`；SKU 只启停、不物理删除，历史订单还能回查。规格先做自由文本（如 `颜色:黑;尺码:M`），不做属性模板和笛卡尔积矩阵，控制范围。

**兼容旧接口**：`products.price / stock / locked_stock / sales` 继续存在，但只是聚合展示字段；不传 `skus` 创建商品时自动生成 `DEFAULT / 默认` SKU，旧 `product_id` 加购解析到默认/首个启用 SKU。旧 `price`/`stock` 更新只在商品恰好有一个启用 SKU 时生效，多 SKU 必须传 `skus`，避免误改某个规格。

**一致性**：购物车唯一键改为 `(user_id, sku_id)`；订单写入 `sku_id / sku_code / sku_spec` 快照；闸门和对账全部按 SKU key。事务里先锁本次结算的购物车行、再按 id 升序锁商品和 SKU，SKU 条件 UPDATE 是库存权威，商品聚合字段在同一事务内增量维护；后台编辑则按最终 SKU 列表重算。预占释放只对真正释放成功的 SKU 做，且 SKU 已停用时只减锁定库存、不增加商品可售聚合。

**取舍**：商品列表的价格/库存有缓存陈旧窗口（列表 TTL 内），下单仍以 SKU 行条件更新为准；旧缓存没有 `skus` 时按未命中处理。管理后台已用 SKU 表格编辑规格，商城详情页按规格切换价格/库存并传 `sku_id` 加购；商品列表仍展示聚合最低价，未做规格模板/笛卡尔积矩阵。

### 附带：两个踩过的真实坑

| 坑 | 现象 | 原因 | 解决 |
| --- | --- | --- | --- |
| viper 环境变量不生效 | 容器里 `MALL_MYSQL_HOST=mysql` 仍然连 127.0.0.1 | `Unmarshal` 只遍历 `AllKeys()`，仅 `AutomaticEnv` 不够 | 对每个 key 显式 `BindEnv` |
| Gin 路由冲突 | `/users/:id` + `/users/me` 启动 panic | 同一层级静态段与参数段冲突 | 当前用户接口改成 `/profile` |
| MySQL 初始化脚本不执行 | 服务启动报 `Table doesn't exist` | `docker-entrypoint-initdb.d` 只在空数据卷执行 | 提供幂等的 `db-init.ts` 手动导入 |

---

## 4. 数据模型

| 表 | 作用 | 关键字段 / 索引 |
| --- | --- | --- |
| `users` | 用户 | `uk_username`、`uk_email`（`NULL` 不占唯一）、`idx_deleted_at` |
| `categories` | 分类 | `parent_id`（0=顶级）、`sort`、软删除 |
| `products` | 商品 | `price` 存分、`stock`/`locked_stock`/`sales`（SKU 聚合展示）、`status`、`idx_category_id` |
| `product_skus` | 商品 SKU | `uk_product_sku_code(product_id,sku_code)`、`uk_product_sku_spec(product_id,spec)`；独立价格/库存/销量/启停/默认标记 |
| `cart_items` | 购物车 | `uk_user_sku(user_id,sku_id)`（唯一索引最左前缀即 `user_id`，不再单建索引） |
| `orders` | 订单 | `uk_order_no`、`idx_user_status_created`（用户维度）、`idx_status_created`（超时扫描维度）；含原价/优惠/实付与券名快照 |
| `order_items` | 订单明细 | `idx_order_id`、商品名/单价/SKU 编码与规格快照 |
| `coupons` | 优惠券模板 | 面额/门槛（分）、发放总量、已领数量、领取使用窗口、启停状态 |
| `user_coupons` | 用户持券 | `uk_user_coupon(user_id,coupon_id)` 每人每券一张；`order_id` 绑定占用订单 |

索引设计可以讲的两点：

1. `cart_items` 只建 `(user_id, sku_id)` 唯一索引——按用户查购物车走最左前缀，多建一个 `idx_user_id` 是浪费；同一商品不同规格可分别加入购物车。
2. `orders` 的联合索引顺序是 `(user_id, status, created_at)`，正好覆盖"我的订单按状态筛选、按时间倒序"的查询。

---

## 5. 鉴权链路

```text
POST /auth/login
  → 查用户（不存在与密码错误返回同一个 20003，防账号枚举）
  → bcrypt 比对
  → 状态校验（禁用返回 20005）
  → 签发 JWT（uid / username / iss / exp，HS256）

后续请求
  → middleware.Auth 解析 Bearer token（验签 + 校验 issuer + 校验过期）
  → 把 user_id 写入 gin.Context
  → RequireActiveUser 按 user_id 查库确认账号仍启用
  → RequireAdmin（仅管理接口）再确认 role=1
  → controller 从 ctx 取 user_id 调用 service
```

**为什么不在 JWT 里放状态/角色**：JWT 一旦签发就改不了。账号被禁用或管理员被降权后，旧 token 在过期前仍能使用，这是权限模型里最常见的洞。当前用 `RequireActiveUser` / `RequireAdmin` 每次查一次主键，换「禁用/降权立即生效」。代价是受保护请求多一次数据库查询；量更大时可以加用户状态版本号 + Redis 缓存，而不是退回把状态放进长期 token。

---

## 6. 统一响应与错误码

```json
{ "code": 0, "message": "ok", "data": {}, "request_id": "..." }
```

| 段位 | 范围 | 说明 |
| --- | --- | --- |
| 1xxxx | 10000-10006 | 通用：内部错误、参数、404、401、403、限流、依赖未就绪（503） |
| 2xxxx | 20001-20005 | 用户与认证 |
| 3xxxx | 30001-30012 | 分类、商品与 SKU（30009 SKU 不存在、30010 SKU 停用、30011 编码重复、30012 规格重复） |
| 4xxxx | 40001-40014 | 购物车、订单、地址与优惠券（40008 幂等请求处理中、40009 收货地址不存在、40010 券不存在、40011 已领完、40012 重复领取、40013 券不可用、40014 未达门槛） |
| 5xxxx | 50001-50002 | 支付回调：验签失败、金额不一致 |

错误码与 HTTP 状态码在 `pkg/errs.HTTPStatus` 里统一映射，controller 不需要关心状态码。

---

## 7. 测试策略

为什么是"接口级黑盒测试"而不是单元测试（面试可能会问）：

- 这个项目的复杂度主要在**事务与并发**，mock repository 的单测恰恰测不到这些；
- 端到端断言能覆盖「鉴权 → 校验 → 业务 → 事务 → 响应」的完整链路；
- 单测适合补在纯函数上（`ParsePriceYuan`、`FormatPrice`、`orderBy` 白名单），成本低、收益高。

现有资产：

| 脚本 | 内容 |
| --- | --- |
| `scripts/smoke.ts` | 82 项断言：注册/登录/鉴权/分类/商品/购物车/下单/支付/发货/确认收货/取消/删除守卫 |
| `scripts/sku-test.ts` | 多规格 SKU：创建/唯一约束/默认规格、按 SKU 加购下单、取消释放、支付销量、停用与公开/管理端可见性、旧接口兼容 |
| `scripts/load.ts` | 20 并发下单正确性验证，检查不超卖；不作为容量基准 |
| `scripts/db-init.ts` | 幂等导入 SQL（解决 initdb 只跑一次的问题） |
| `scripts/idem-test.ts` | 幂等键：10 并发同 key 只出 1 单、库存只减 1、重放同 id |
| `scripts/ratelimit-test.ts` | 限流：登录/下单 burst 之后返回 429，带 `Retry-After` |
| `scripts/pay-test.ts` | 支付回调：错误签名/过期时间戳/篡改报文 401、金额不一致 400、重复回调幂等、已取消订单 409 |
| `scripts/address-test.ts` | 收货地址：CRUD、默认切换、越权 404、上限 20、用地址下单快照、删地址不影响历史订单（24 项） |
| `scripts/coupon-test.ts` | 优惠券：并发领取不超发、重复领取、失效/越权券、订单金额、取消退回、支付后保持已使用、并发用券、停发与幂等重放（52 项） |
| `go test ./...` | 纯函数与 Redis 依赖单测：幂等键、库存闸门、限流（miniredis）、分类树、SKU 校验/聚合、支付签名 |

CI（GitHub Actions）跑 `go` 四个检查、`admin`/`mall-web` 前端矩阵 typecheck+build、`scripts` 类型检查、`docker compose config` 和 Grafana 看板 JSON 校验；不启动 MySQL/Redis/RocketMQ，因此 E2E 脚本仍在本地执行。

---

## 8. 已知不足（主动说，比被问出来好）

| 不足 | 影响 | 改进方向 |
| --- | --- | --- |
| 订单状态机 | 已覆盖待支付→已支付→已发货→已完成，以及待支付→已取消；缺退款/退货 | 退款要处理库存回补与资金原路退回 |
| 支付回调仍是模拟网关 | 没有第三方支付流水、退款回调与日终对账 | 真实接入时补 `payments` 表、退款与对账任务 |
| 权限只有用户/管理员两级 | 管理后台已有，但没有权限点/租户隔离 | 权限点/RBAC 表、租户维度 |
| 常见业务模块未做 | 评价、站内信未实现；收藏、优惠券已补主链路 | 按面试方向取舍 |
| 优惠券范围 | 仅满减券；不支持分类限制、叠加、支付后退款退券与过期任务 | 当前靠唯一索引/条件更新/CAS 保证正确性；更复杂营销规则按需扩展 |
| 搜索走 `LIKE %x%` | 数据量大时全表扫 | 全文索引 / ES |
| 缓存只覆盖商品详情与列表 | 购物车、订单仍查库 | 热点缓存 + 本地二级缓存 |
| 分页用 OFFSET | 深分页越翻越慢 | keyset（游标）分页 |
| 无链路追踪 / 未接告警通知 | 跨服务排查靠日志与 request_id；Grafana 看板与 7 条告警规则已有，但告警只在 Prometheus 中查看，未接 Alertmanager/通知渠道 | 下一步接 Alertmanager 通知 + OpenTelemetry |

---

## 9. 高频追问 Q&A

**Q：为什么不用 `AutoMigrate`？**
A：DDL 当成代码管理，能 review、能回滚、能写注释和索引；AutoMigrate 在改字段类型时行为不可控，生产上风险大。

**Q：为什么 service 返回 `*BizError` 而不是普通 error？**
A：需要携带「对外文案 + 错误码 + 对内原因」三样信息。controller 只做类型转换，不用 switch 判断业务分支。

**Q：JWT 怎么主动失效？**
A：目前不能，这是无状态的代价。可加 Redis 黑名单（按 jti）或缩短有效期 + refresh token。

**Q：订单号为什么用「时间戳 + 随机数」？**
A：14 位本地时间戳便于排查，后接 8 字节密码学随机数（16 位 hex）降低同秒碰撞概率；`uk_order_no` 仍是最终兜底，冲突时不会产生脏数据。生产级高吞吐可进一步换 ULID/Snowflake 并对唯一冲突重试。

**Q：为什么不给订单加软删除？**
A：订单是财务数据，业务上只允许状态流转（取消），不允许物理/逻辑删除，否则对账会缺数据。

**Q：库存用乐观锁（version）行不行？**
A：可以，但高并发下重试成本高、失败率高。扣减场景用条件更新更直接；乐观锁更适合"读多写少、冲突少"的场景。

**Q：多个实例部署，定时任务会不会重复执行？**
A：会。需要分布式锁（Redis SETNX）或选主，或者用消息队列的延迟消息替代轮询。

**Q：`request_id` 怎么串起来的？**
A：中间件优先生成/透传 `X-Request-ID`，写入 gin.Context；访问日志与错误日志都带上它，响应体也返回，用户报障时能用它定位整条链路。

**Q：价格为什么不用 `DECIMAL`？**
A：`DECIMAL` 在 Go 里没有原生类型，要么用字符串要么引第三方 decimal 库。存「分」用 `int64` 最简单也最不容易错，展示层再格式化。

**Q：这套代码要上生产还差什么？**
A：幂等、限流、超时取消、缓存、监控告警、CI/CD、密钥管理、SQL 变更流程（如 golang-migrate），以及压测与容量评估。

---

## 10. 三分钟演示脚本

1. **启动**：`docker compose -f deploy/docker-compose.yml up -d --build`，`curl /healthz` 返回 ok。
2. **讲结构**：打开目录树，说明 `router → controller → service → repository → model` 的单向依赖，以及 `controller 不出现 gorm` 这条约束。
3. **登录**：`POST /auth/login` 拿 token，`GET /profile` 带上它；去掉 token 演示 401 + `10003`。
4. **越权**：普通用户 token 调 `POST /categories` → `403 / 10004`；改库把 `role` 置 1 后**不重新登录**再调 → 200（证明角色是实时查库的）。
5. **下单**：先在「个人中心 → 收货地址」添加一条地址，结算时它会默认选中（也可切回手动填写）；到「个人中心 → 优惠券」领一张达到门槛的券，加购 → 结算选券 → 下单 → 看优惠金额与库存 10→8；再取消 → 库存回到 10，券退回可用。另一笔支付后，用管理员 token 在后台点「发货」，再用买家 token 点「确认收货」，状态 1→3→4。
6. **讲超卖**：跑 `load.ts --concurrency 20 --stock 5`，现场看「成功 5 / 库存不足 15 / 最终库存 0」。
7. **讲缓存**：连续两次 `curl -i /api/v1/products/1`，`X-Cache` 从 `MISS` 变 `HIT`；再从另一个实例（8081）访问，仍然是 `HIT`——两个进程共享同一份 Redis 缓存。
8. **收尾**：打开 `docs/interview.md` 第 8 节，主动讲已知不足和下一步，比被问出来更加分。

---

## 11. Redis 缓存设计（后加模块）

### 11.1 缓存什么

缓存 **商品详情** `GET /api/v1/products/:id` 和 **公开商品列表** `GET /api/v1/products`：读多写少、热点集中。购物车、订单不缓存——它们带用户维度，必须实时；列表缓存只有 30s 短 TTL + 版本号失效，库存变化不逐单清列表。

```text
mall:product:detail:{id}     商品详情 JSON，TTL 60s + 0~20% 随机抖动
mall:product:detail:{id}     空值标记 "__NULL__"，TTL 30s
mall:product:detail:{id}:lock  分布式锁，SETNX + 5s 过期
```

### 11.2 读取流程（重点）

```text
1. 读缓存
   ├─ 命中且未逻辑过期 → HIT，直接返回
   ├─ 命中但已逻辑过期 → STALE，先返回旧值，同时后台异步刷新
   └─ 未命中（首次访问 / 写操作刚删除缓存）→ 走下面同步回源
2. singleflight（进程内合并同一 key 的并发请求）
3. singleflight 内部再查一次缓存（双检）
4. 尝试 Redis 分布式锁 SETNX(key:lock, token, ttl)
   ├─ 抢到锁 → 再查一次缓存（三检）→ 回源 DB → 写缓存 → 释放锁（Lua 比对 token）
   └─ 没抢到 → 说明别的实例正在回源，重试读缓存 5 次 × 50ms
               仍没有 → 兜底直接查库（宁可多查一次，也不让用户等）
```

**为什么是 singleflight 在前、Redis 锁在后**：

- singleflight 只解决**单进程**的重复回源，两个实例各有各的 singleflight，挡不住跨进程并发；
- Redis 锁解决**跨实例**互斥，但它有网络开销，让所有请求都去抢锁是浪费；
- 先用 singleflight 把本进程的并发压成 1，再让这 1 个去抢分布式锁，两层各管一段，网络开销最小。

### 11.3 四个经典问题

| 问题 | 做法 |
| --- | --- |
| 穿透（查不存在的 id） | 空值标记 `__NULL__`，TTL 30s（同样按比例抖动，避免集体过期） |
| 击穿（热点 key 过期瞬间） | 逻辑过期 + 异步刷新（singleflight + Redis 锁兜底） |
| 雪崩（大批 key 同时失效） | TTL 加 0~20% 随机抖动（按比例，`redis.jitter_ratio` 可调，0 关闭） |
| 一致性（改了数据） | 写操作后**删除**缓存（delete-on-write），而不是更新缓存 |

**为什么是删除而不是更新**：并发更新缓存可能把旧值写回去（先查库的请求后写缓存），删除则让下一次读自然回源，顺序问题交给数据库。

### 11.4 锁的安全细节

- 锁的 value 是随机 token，释放时用 Lua 先比对再删除，避免「锁已超时被别人拿走，自己却删了别人的锁」；
- 锁 TTL 5s 且不自动续期；**后台刷新超时绑定为锁租期的 2/3（≈3.3s）**，保证刷新先于锁过期结束，否则数据库最慢时会恰好失去互斥，多实例同时回源；启动校验 `lock_ttl >= 2s`，防止刷新超时小到必然超时；
- 真超时了宁可让下一个请求重来，也不引入看门狗复杂度；
- 释放锁用独立的 `context.Background()`，避免请求被取消后锁一直不释放。

### 11.5 降级

- 启动时连不上 Redis：`WARN` 日志 + 服务继续启动，以无缓存模式运行；
- 运行中 Redis 报错：读写缓存失败只记日志，业务照常走数据库；
- 结论：**缓存是加速层，不能变成单点故障**。降级后 QPS 会掉，但功能不挂。

### 11.6 可观测性

商品详情响应带 `X-Cache: HIT|MISS`，测试脚本据此断言「首次 MISS → 再次 HIT → 更新后重新 MISS」，不用去翻 Redis。

### 11.7 已知取舍

- 缓存里包含商品聚合库存与 SKU 库存：下单/取消在**事务提交后**删除相关商品缓存，所以不会出现「刚下完单还显示旧库存」；只有并发写的极短窗口内可能读到旧值；
- 改分类名会失效该分类下所有商品缓存（`ListIDsByCategory` + pipeline），`category_name` 立即更新；
- 多实例 + 锁只能降低回源概率，不能完全消除（锁超时或 Redis 抖动时仍可能重复查库），属于可接受的「至少一次回源」。

### 11.8 熔断（别让缓存拖慢主流程）

只做「失败就降级」还不够：Redis 网络不通时，每次请求都要白等 2s 读超时，服务会比没缓存还慢。

```text
连续失败 3 次 → 打开熔断 30s → 期间直接跳过缓存（ErrCircuitOpen）
冷却结束 → 半开：CAS 只放一个探测请求，其余继续跳过
探测成功 → 恢复；探测失败 → 立刻重新熔断 30s
```

实现要点：

- 计数用 `atomic.Int32`，截止时间用 `atomic.Int64`，探测权用 `atomic.Bool` 的 CAS，请求路径无锁；
- 阈值与冷却来自配置 `redis.breaker_threshold` / `redis.breaker_cooldown`，改配置或环境变量即可调整，不用重新编译；
- **半开只放一个请求**：否则冷却到点瞬间来一批请求，会一起打到还没恢复的 Redis 上；
- 熔断期间 `TryLock` 也直接返回，**不做 5×50ms 的锁等待**，避免雪崩时请求集体变慢；
- 熔断打开时不打 WARN 日志（否则日志本身也会被打爆）；
- 先序列化再探测熔断：序列化失败不应该占用探测权，否则探测权会被永久占住。

面试可以答：「缓存的失败模式要设计成 fail-fast，而不是 fail-slow。」

### 11.9 逻辑过期（防击穿的另一种解法）

上面的「互斥锁」是**阻塞式**方案：没抢到锁的请求要么等，要么查库。逻辑过期是**非阻塞式**：

```text
value 外面包一层信封：{ expire_at: UnixNano, data: {...} }
Redis key 的物理保留时间 = max(逻辑 TTL × 3, redis.stale_retention)
  —— 逻辑过期后 key 还要撑住一段，才能「返回旧值 + 异步刷新」；但最终必须回收

读的时候：
  now <= expire_at → 直接返回（HIT）
  now >  expire_at → 立刻返回旧值（STALE），同时后台异步刷新
```

对比：

| 维度 | 互斥锁（未命中时重建） | 逻辑过期（过期时先返回旧值） |
| --- | --- | --- |
| 请求延迟 | 未命中时阻塞到回源完成 | 只有一次 Redis 读，永不阻塞 |
| 数据一致性 | 强，读到就是新值 | 最终一致，可能读到旧值 |
| 缓存缺失 | 会出现（写操作删除后） | 基本不会，key 一直存在 |
| 实现复杂度 | 中 | 高（信封、异步刷新、去重） |

实现要点：

- 异步刷新用 `singleflight.DoChan`：重复的过期请求不会各起一个 goroutine，也不会阻塞调用方；
- 刷新协程用独立的 `context.Background()`，否则请求返回后 context 被取消，刷新直接失败；
- 抢锁前后各查一次缓存，避免重复回源；
- **刷新失败指数退避**：第 n 次连续失败等待 `min(1s×2^(n-1), 30s)` 再叠加 50% 抖动，数据库抖动时重试频率逐级下降；退避期间请求继续拿旧值；
- 写操作仍然是**删缓存**：删掉后下一次读是 MISS，走同步路径，保证写后立即可见；
- 旧格式（裸 JSON、没有信封）被当作已过期，读一次就自动升级成新格式。

**取舍（面试可以直接讲）**：写操作删缓存和异步刷新之间有一个极短窗口，刷新线程可能把旧值写回去，属于最终一致；要强一致就不要缓存，或退回互斥锁方案。

### 11.10 列表缓存（版本号失效）

列表比详情难做，因为过滤组合（页码、分类、关键词、价格区间、排序）是指数级的，**写操作后无法枚举出所有受影响的 key 去删**。

方案是版本号：

```text
mall:ver:product:list              ← 版本号，写操作时 INCR
mall:product:list:{version}:{hash} ← 查询条件的哈希进 key

读：GET 版本号 → 拼 key → 命中直接返回
写：INCR 版本号 → 所有旧 key 立刻不可达，随 TTL 自然回收
```

实现要点：

- 旧 key **不删除**，靠 `list_ttl`（默认 30s）自然过期，避免 `SCAN` + 批量 `DEL` 打爆 Redis；
- 载荷是 `{items, total}` 一起缓存，命中时不必再查一次 `COUNT(*)`；
- 并发回源只用 `singleflight`（同进程合并），**不抢 Redis 锁**：列表回源是单条 SQL，漏一两次可以接受，锁的收益抵不上成本；
- 库存/销量变化（下单、取消）**不**递增版本号，列表最多陈旧一个 `list_ttl`；下单以数据库的原子扣减为准。如果每笔订单都清列表缓存，命中率会直接崩掉；
- 创建商品默认下架，不影响上架列表，因此不递增版本号；更新、上下架、删除才递增。

| 场景 | 处理 |
| --- | --- |
| 商品改名/改价/上下架/删除 | 详情 key 删除 + 列表版本号 +1 |
| 下单/取消（库存销量变化） | 只删详情 key，列表等 TTL 过期 |
| 分类改名 | 删该分类下所有商品详情 key + 列表版本号 +1 |

## 12. 订单超时自动取消（后加模块）

待支付订单会一直占用 `locked_stock`，所以必须有兜底：超时未支付就自动取消并释放锁定。

### 12.1 三种方案

| 方案 | 取消延迟 | 复杂度 | 额外依赖 |
| --- | --- | --- | --- |
| 定时扫表 | 最多一个扫描间隔 | 低 | 无 |
| Redis ZSET 延时队列 | 秒级 | 中 | Redis 必须可用 |
| MQ 延迟消息 | 秒级 | 高 | 引入 MQ |

**最终选型**：RocketMQ 延迟消息做主路径（秒级精确），定时扫表做兜底（消息丢失/消费者不可用时接管）。两者都走同一套状态 CAS，谁先到谁生效，互不冲突。

单用扫表也能工作，但最坏要等一个扫描周期；单用 MQ 则怕消息丢失和消费者故障。组合起来：正常延迟 ≤ 几秒，故障时兜底可控。

### 12.2 关键实现

```text
每 10s：
  SELECT * FROM orders
   WHERE status = 0 AND created_at < now - 30m
   ORDER BY id ASC LIMIT 200          -- 走 idx_status_created
  ↓
  逐单、每单一个独立事务：
    UPDATE orders SET status = 2 WHERE id = ? AND status = 0        -- CAS
    UPDATE product_skus SET stock = stock + ?, locked_stock = locked_stock - ?   -- 逐项释放
  ↓
  事务提交后再删商品详情缓存
```

要点：

- **每单一个事务**：200 单塞进一个事务会锁住太多行，且单张失败要整批回滚；
- **CAS 幂等**：扫描到取消之间用户可能刚好支付，`status = 0` 条件保证只有一方成功，另一方 0 行影响直接跳过；
- **多实例安全**：两个容器扫同一批订单也只会有一单被取消一次，不需要分布式调度；
- **单张失败不中断**：记 WARN，下一轮扫描自然重试；
- **按 id 升序 + LIMIT**：避免深分页，也避免老订单被新订单饿死。

### 12.3 边界

| 场景 | 结果 |
| --- | --- |
| 扫描之后、取消之前用户支付了 | CAS 失败 → 跳过，不会误释放库存 |
| 用户手动取消与定时任务并发 | 同上，只有一个成功 |
| 释放库存时 `locked_stock` 不足 / SKU 不存在 | 记日志后跳过该 SKU，**订单照常取消**；不凭空回补可售库存，避免人为超卖 |
| 服务重启 | 任务随进程退出，重启后继续扫描，未取消的订单不会丢 |
| 待支付订单堆积超过 `scan_batch` | 下一轮接着扫，按 id 推进不会饿死 |

### 12.4 配置

```yaml
order:
  timeout: 30m                  # 超时阈值 = 延迟消息的延迟时长
  scan_interval: 5m             # MQ 正常时的兜底扫描
  scan_interval_degraded: 10s   # MQ 失败/未启用时的扫描
  scan_batch: 200               # 单轮最多处理多少单

mq:
  enabled: true
  name_server: 127.0.0.1:9876
  producer_group: mall-producer
  consumer_group: mall-order-timeout
  topic: mall_order_timeout
  delay_level: 0                # 0 = 按 timeout 自动映射
```

环境变量：`MALL_ORDER_TIMEOUT` / `MALL_ORDER_SCAN_INTERVAL` / `MALL_ORDER_SCAN_INTERVAL_DEGRADED` / `MALL_ORDER_SCAN_BATCH` / `MALL_MQ_ENABLED` / `MALL_MQ_NAME_SERVER`。
演示时可以用 `MALL_ORDER_TIMEOUT=1m` 把等待缩短到一分钟。

### 12.5 RocketMQ 延迟消息（主路径）

**为什么用 4.9.7**：延迟消息有 18 个固定档位（1s、5s、10s、30s、1m…30m、1h、2h），30 分钟正好落在第 16 档，不需要 5.x 的 timer wheel 和 proxy 组件。代价是只能取档位，所以做了**向上取整映射**：

```go
func DelayLevel(delay time.Duration) int {
	for i, d := range delayLevels {
		if delay <= d { return i + 1 }
	}
	return len(delayLevels) // 超过 2h 固定最高档
}
```

向上取整保证消息**只会晚到、不会早到**。如果真的早到（人工配了小档位），消费者会检测 `created_at + timeout` 尚未到期，直接跳过并交给扫表。

**链路**：

```text
事务提交 → SendDelay(order_id, 延迟=timeout) → 消费端 CancelExpired(orderID)
```

关键约束：

1. **消息不是强一致的一部分**：发送失败只记 WARN、把 `mqHealthy` 置 false，下单照常成功；
2. **幂等**：消费端复用 `CancelExpired`，订单状态 CAS 保证重复投递只有第一次生效；
3. **重试**：`Handle` 返回 error 时 RocketMQ 自动重投，16 次后进死信队列；
4. **脏消息**（JSON 解析失败）直接确认，避免毒消息刷屏重试。

**降级开关**：

```text
mqHealthy = 最近一次 SendDelay 是否成功
   ├ true  → 扫描间隔 5m（兜底）
   └ false → 扫描间隔 10s（接管）
```

所以 RocketMQ 整个挂掉时，系统自动退回"纯扫表"模式，对外无感。

**部署注意**：broker 注册到 namesrv 的地址由 `broker.conf` 的 `brokerIP1` 决定。

| 运行方式 | brokerIP1 |
| --- | --- |
| 本机 `go run` | `127.0.0.1` |
| docker compose 里的 app 容器 | `host.docker.internal` |

改完要重启 broker 才生效。

## 13. 库存准入闸门与对账（Phase 2）

**为什么加**：条件 UPDATE 能保证不超卖，但热点商品上大量"必然失败"的请求仍然要打到数据库排队。闸门的作用是先在 Redis 里把它们挡掉，数据库只处理可能成功的请求。

**一句话定位**：Redis 挡流量，MySQL 做裁决——闸门的所有失败路径都放行（fail-open），所以它挂掉只会让系统退回纯 MySQL 模式，不会拒单。

**三个必须说清的设计点**：

1. **`-2` 语义**：avail key 不存在时返回 `-2`，表示"未预热"，跳过闸门而不是判定没库存。冷启动立刻可用，预热交给对账。
2. **release 幂等**：以 `mall:stock:sku:reserve:{order_no}` 的记录为准，没记录就是已释放；且 avail key 缺失时只删记录、不加库存，等对账写回，避免凭空调大。
3. **令牌 TTL > 订单超时**（配置强制校验）：否则订单还没到期令牌先过期，对账会把可用量写大。

**对账**：按 id 游标轮转，`MGET` 一页后与 MySQL 比较，不等就覆盖；只写 Redis，从不写 MySQL，方向单向收敛。启动即跑一轮，兼作预热。

**取舍（主动说）**：

- 管理端改库存是覆盖语义，`SET` 落盘前有毫秒级窗口会按旧值（偏小）拒绝 → 少卖不多卖；
- 回滚令牌失败只打 WARN，靠 TTL + 对账兜底，不做重试队列；
- 池化不了 Redis 与 MySQL 的原子性，所以从来不承诺"Redis 扣成功就一定下单成功"。

**高频追问**：

| 问题 | 答法 |
| --- | --- |
| Redis 挂了怎么办 | fail-open，WARN + 走 MySQL，监控上会看到 DB QPS 上升 |
| 为什么不让 Redis 当权威 | 那就需要预占 + 异步落库 + 复杂对账，多一个权威多一类不一致 |
| 怎么证明没超卖 | `load.ts` 20 并发抢 5 件，成功数恒为 5，最终 `stock=0` |
| 怎么证明对账有效 | 手工把 avail 改成 999，等一轮对账后应回到 MySQL 值 |

## 14. 可观测性：Prometheus 指标与 Grafana 看板

**为什么做**：日志能回答"这一单为什么失败"，指标回答"整体健康吗、故障从什么时候开始"。

**一句话定位**：指标是旁路，关掉或采集失败都不影响主流程；开关是配置项，代码里没有 `if enabled` 分支。

**15 个自定义指标分三层**：

| 层 | 指标 | 能回答什么 |
| --- | --- | --- |
| 接口 | `mall_http_requests_total` / `..._duration_seconds` / `..._in_flight_requests` | QPS、错误率、P99、是否堆积 |
| 业务 | `mall_orders_created_total{result}` / `..._canceled_total{trigger}` / `..._paid_total` / `mall_cache_requests_total` | 下单成功率、超时取消量、缓存命中率 |
| 中间件 | `mall_stock_gate_decisions_total` / `..._errors_total` / `mall_stock_reconcile_*` / `mall_mq_messages_total` | 闸门挡了多少、什么时候 fail-open、对账是否卡住、MQ 是否在重试 |

**三个必须说清的设计点**：

1. **基数控制**：HTTP 的标签用 `c.FullPath()` 路由模板，不是原始 path——否则 `/orders/1`、`/orders/2` 每个 id 一条时间序列，几天就把 Prometheus 打爆。未匹配路由统一记 `unmatched`。
2. **标签只放枚举**：`result`、`decision`、`op` 都是有限集合；订单号、商品 id 这类高基数字段一律不进标签，放日志里。
3. **nil 即关闭**：`metrics.New(false)` 返回 nil，方法在 nil 接收者上直接 return。业务代码不需要判断开关，也不会因为漏判而 panic。

**口径要和业务一致**（容易被追问）：

- `orders_created{result="out_of_stock"}` 对应业务码 40004，是**正常结果**；参数错误、DB 失败才记 `error`；
- 闸门的 `skip_unwarmed` 和 `fail_open` 要分开：前者是冷启动的正常态，后者才说明 Redis 有问题；
- 对账的 `last_success_timestamp` 比"修了多少条"更有用——`time() - ...` 超过两个周期就说明任务卡住了。

**高频追问**：

| 问题 | 答法 |
| --- | --- |
| 指标会不会拖慢接口 | 内存里原子累加，纳秒级；直方图固定桶，不做分位数计算（分位数交给 PromQL） |
| 为什么不用 gin-prometheus 中间件 | 它默认拿原始 path 当标签，基数不可控；自己写 10 行反而更安全 |
| `/metrics` 要不要鉴权 | 本地/内网不鉴权；对外应单独端口或网关限源，不能和业务接口混在一起暴露 |
| 怎么发现闸门把库存判少了 | `gate_decisions{decision="reject"}` 与 MySQL 实际扣减失败数对比；差异持续存在就查对账 |
| 监控做到哪一步 | Compose 内置 Prometheus + Grafana，自动加载数据源与看板，配置了 7 条告警规则；目前未接 Alertmanager，告警状态在 Prometheus `/alerts` 查看，通知渠道是下一步 |

**落地形态**：`deploy/monitoring/` 下用配置文件管理抓取目标、Grafana provisioning 和看板 JSON；看板覆盖 QPS、5xx、P95、下单/支付/取消、限流、缓存命中、闸门与对账、MQ；告警包括实例不可达、5xx > 5%、P95 > 1s、下单错误、闸门 Redis 错误、对账 15 分钟未成功、MQ 错误。所有监控端口只绑定 `127.0.0.1`。

## 15. 下单幂等（Idempotency-Key）

**场景**：用户连点、前端超时重发、网关重试，同一个「下单意图」到达多次。没有幂等键时，重复请求会各自扣库存、各自建单。

**方案**：Redis 抢锁 + MySQL 唯一索引，缺一不可。

- Redis `SET NX EX`：常见重复请求在进入事务前就被挡住，数据库没有任何压力；
- `orders.uk_user_idem(user_id, idempotency_key)`：Redis 宕机/过期/清库时的最后一道闸，保证数据库层面也只可能有一笔。

**三种返回**（面试要能一口说清）：

| 情况 | 返回 |
| --- | --- |
| 首次请求 | 200，正常建单 |
| 同 key 请求正在进行 | `409 / 40008 请求处理中`（客户端稍后重试即可，不要重试成新请求） |
| 同 key 已经成功过 | 200，返回**同一笔订单**（幂等重放） |

**边界与取舍**：

1. `idempotency_key` 允许 `NULL`（唯一索引允许多个 NULL），所以老客户端不传 key 时照常下单，不会互相冲突；
2. 去重窗口 = `idempotency_ttl`（默认 24h），过期后同 key 会再下一单；
3. 同 key 不同 payload 返回首单结果，服务端不校验指纹——这是客户端契约；
4. Redis 挂了：fail-open 继续下单，并发下会有一个请求撞 `1062`，回查后返回已有订单，**用户永远只会看到一笔**。

**高频追问**：

| 问题 | 答法 |
| --- | --- |
| 为什么不只用 Redis | Redis 会丢数据、会过期，唯一索引才是权威；只用 Redis 就有重复建单窗口 |
| 为什么不用分布式锁 | 锁只保证互斥，不保证「重放返回旧结果」；幂等需要把结果存下来 |
| 撞了 1062 为什么不算错误 | 说明同 key 已经成功过，回查返回即可；把数据库错误抛给用户才是错的 |
| 怎么验证 | `idem-test.ts`：10 个并发同 key 只出 1 单、库存只减 1、重放同 id |

## 16. 接口限流

**要挡什么**：登录撞库、下单连点/脚本刷。限流放在业务之前，超限的请求连 controller 都不进。

**实现**：Redis 令牌桶，Lua 一次完成「按时间补充 → 判断 → 扣减 → 回写」。

| 接口 | 维度 | 默认值 |
| --- | --- | --- |
| 登录 | IP | 5/s，burst 10 |
| 下单 | 用户 | 20/s，burst 50 |

**为什么下单按用户、登录按 IP**：下单请求一定带 token，用户维度最准；按 IP 会误伤同一出口 IP 后的正常用户。
登录没有身份，只能按 IP。

**fail-open**：Redis 挂了就放行 + WARN。限流失效的代价是「可能被刷一阵」，而拒绝全部请求的代价是「服务全挂」。

**参数怎么定**：`burst` 是瞬时容忍度。库存正确性脚本会并发发出 20 个下单请求，所以 `order_burst` 必须 ≥ 20，否则会出现「限流挡住测试」的假故障；这不代表系统的容量上限是 20 并发。

**高频追问**：

| 问题 | 答法 |
| --- | --- |
| 为什么不用内存计数器 | 多实例部署时各算各的，等于把阈值放大 N 倍；Redis 才是全局口径 |
| 为什么用令牌桶不用固定窗口 | 固定窗口在窗口边界会放过两倍流量；令牌桶平滑且能表达「突发容忍」 |
| 限流和幂等的区别 | 限流管「频率」，幂等管「同一意图重复执行」；连点既可能被限流挡，也可能被幂等键去重 |

## 17. 分类树

**模型**：邻接表（`parent_id`，0 为顶级），最多 3 级。选邻接表而不是闭包表：分类量小、读多写少、
层级固定 3 层，邻接表最简单；闭包表是给「任意深度祖先查询」用的，这里属于过度设计。

**三个容易漏的校验**（都在 `PUT /categories/:id` 移动父级时）：

1. **不能挂到自己下面**：`parent_id == id`；
2. **不能挂到子孙下面**：沿目标父级的祖先链往上走，遇到自己就拒绝——否则成环，树接口会无限递归；
3. **移动后子树不能超限**：只检查「新父层级 + 1」是不够的，被移动的节点可能带着子树；
   正确口径是「新父层级 + 当前子树高度 ≤ 3」。

**建树的坑**：

| 问题 | 处理 |
| --- | --- |
| 父节点不存在（孤儿） | 提升为根，而不是整棵子树消失 |
| 数据被外部改出环 | `visited` 兜底，避免无限递归拖死进程 |
| 顺序 | 列表按 `sort, id` 升序，建树时保持子节点相对顺序即可 |

**为什么不加 Redis 缓存**：分类总量小、写少读多，列表查询走 `idx_parent_id` 足够快；
真要加也是给整棵树做版本号缓存，而不是缓存单个节点。

**高频追问**：

| 问题 | 答法 |
| --- | --- |
| 为什么限制 3 级 | 更深的前端渲染/筛选/运营都失控；3 级覆盖「大类→中类→小类」 |
| 怎么查某分类下所有商品 | 按树展开成 id 集合，`category_id IN (...)`；列表缓存 key 放展开后的 id 集合，树变了 key 自然变 |
| 为什么不缓存整棵树 | 分类量小，全量取一次很快；真要优化是给树做版本号缓存，而不是缓存单个节点 |
| 删除分类为什么拒绝 | 有子分类或商品时删了会造成悬挂引用；运营需要先清空或改挂 |
| 怎么防止脏数据成环 | 应用层拦截；数据库没有外键/触发器兜底，属于已知边界 |

## 18. 权限模型

**现状**：两种角色。注册接口永远只产生 `role=0` 的普通用户；管理员（`role=1`）能做分类/商品的写操作、
查用户列表，普通用户只能操作自己的购物车和订单。第一个管理员由运维执行 SQL 授予，应用不提供提权接口。

**为什么角色不放进 JWT**：JWT 一旦签发就改不了。管理员被降权/禁用后，旧 token 在过期前依然有效，
管理接口就会继续放行，这是权限模型里最常见的洞。`RequireAdmin` 每次请求按 `user_id` 查一次库，
换「改完立即生效」；管理员接口调用频率低，一次主键查询可以接受。

**中间件顺序**：普通用户接口是 `Auth`（解析 token → 写 `user_id`）→ `RequireActiveUser`（查库确认状态）；
管理接口是 `Auth` → `RequireAdmin`（查库确认角色 + 状态）。拆开是为了复用鉴权解析，
同时把「账号是否仍允许交易」和「是否是管理员」分别表达清楚。

**注册限流**：`POST /users` 按 IP 令牌桶（默认 5/s、burst 20）。burst 设大一点是为了容纳压测脚本
初始化 N 个账号；脚本遇 429 会等待令牌补充后重试。指标带 `scope="register"`。这是测试初始化流量，不是容量基准。

**高频追问**：

| 问题 | 答法 |
| --- | --- |
| 为什么不在注册接口加 role 参数 | 那是自助提权，任何客户端都能把自己变成管理员 |
| 管理员降权什么时候生效 | 立即，因为每条管理请求都查库；登录态本身不失效 |
| 查库会不会慢 | 管理接口调用频率低，主键查询毫秒级；真嫌慢再上角色缓存/版本号 |
| 为什么不直接用 RBAC 表 | 当前只有两种角色，硬编码够用；多角色多权限点再拆表 |
| 怎么保证不会漏保护 | 所有写路由集中在 `admin` 组，加新写接口时只能往这个组里加；测试里有一条普通用户 403 断言 |

## 19. 支付回调：验签与幂等

**场景**：客户端支付成功 → 支付平台异步回调商户。回调可能重复（平台重试）、乱序（先 FAILED 后 SUCCESS）、
延迟（网络抖动），也可能被人伪造直接打接口。目标是：只记一次支付、拒绝伪造、重复回调也回复成功。

**签名**（`pkg/pay`）：

```text
X-Pay-Timestamp: 10 位 unix 秒
X-Pay-Signature: hex(HMAC-SHA256(secret, timestamp + "." + rawBody))
```

- 为什么签原始字节：JSON 反序列化再序列化，字段顺序与空格都可能变化，拿结构体回拼的签名必然对不上。
  中间件读 raw body 验签，再用 `io.NopCloser(bytes.NewReader(raw))` 放回去给 Controller 绑定；
- 为什么时间戳也进签名：只有签名的话，截获的报文可以无限重放；带上时间戳并校验 `max_skew=5m` 后，过期报文直接拒绝；
- 比较签名用 `hmac.Equal`，常数时间；报文限制 1 MiB，验签前不能先被大包打爆内存。

**处理顺序**（`HandlePaymentCallback`）：

1. 验签（中间件）→ 失败 `401 / 50001`；
2. 按 `order_no` 查订单 → 不存在 `404 / 40003`；
3. 金额按分与 `total_amount` 严格比对 → 不一致 `400 / 50002`；
4. 状态判断：
   - 已支付 / 已发货 / 已完成 → 直接返回 200（幂等，**不重复确认库存**；延迟回调时状态可能已推进）；
   - 已取消 → `409 / 40006`（钱到了但单没了，需要退款/人工，不能静默吞）；
   - 待支付 → `MarkPaidByOrderNo` 状态 CAS + 确认库存（`locked_stock → sales`）。

**并发重复回调**：两个回调同时读到待支付，都尝试 `UPDATE ... WHERE status=0`。
MySQL 行锁让一个成功、一个 `affected=0`。输的一方不能在自己的事务里回查：
`REPEATABLE READ` 快照仍可能看到「待支付」，会把合法重试误报成 409。正确做法是先回滚，
事务外用新读视图回查，已支付就返回 200；`UPDATE` 会等赢得方提交后才返回 `affected=0`，所以一定看得到。
所以「网关重试 + 并发」两个维度都只会有一次库存确认（`confirmStock` 只在 CAS 成功的事务里调用）。

**高频追问**：

| 问题 | 答法 |
| --- | --- |
| 重复回调为什么要返回 200 | 网关重试是常态，返回错误会触发无限重试；订单已支付说明事情已完成，成功是准确答复 |
| 返回 200 怎么保证不是"没处理" | 状态先查后 CAS；真正迁移的事务里才执行确认库存、清缓存、`mall_order_paid_total` 指标 |
| 并发重复回调为什么不能事务内回查 | `REPEATABLE READ` 下本事务快照可能仍是待支付；回滚后用新读视图回查，或改用 `SELECT ... FOR UPDATE`（当前代码取前者） |
| 已取消订单收到支付成功怎么办 | 当前返回 409 暴露异常，不做自动"复活订单"或退款；真实系统要进退款队列 |
| 为什么不校验 order 归属用户 | 回调方是网关，没有用户身份；它拿订单号+签名来，归属由签名和金额保证 |
| 和 `POST /orders/:id/pay` 什么关系 | 后者是前端模拟支付按钮，校验订单归属；两者共用 `confirmStock`，CAS 各自持有 |
| 回调接口要不要限流 | 目前靠验签挡伪造、时间窗挡重放；真实网关 IP 白名单 + 限流也常见，当前未加 |
| 还缺什么 | `payments` 流水表（存 `trade_no`）、退款回调、日终对账、重复支付检测 |

## 20. 收货地址簿：快照与默认地址

**建表**（`user_addresses`）：`user_id`、收货人/手机、省市区、详细地址、`is_default`。
所有读写 SQL 都带 `user_id` 条件，越权按 `404 / 40009` 处理，不暴露地址是否存在。

**默认地址一致性**：
- 第一条地址自动默认；`is_default` 只代表「设为默认」的意图，编辑默认地址传 `false` 不会取消默认，避免出现无默认可用的状态；
- 设置默认：同一事务内先 `UPDATE ... SET is_default=0 WHERE user_id=?`，再把目标地址置 1；地址写操作先锁用户行，串行化同一用户的默认切换与数量上限检查；
- 删除默认：同一事务内删除后取 `ORDER BY updated_at DESC LIMIT 1` 的剩余地址提升为默认；
- 数据库兜底：`013_user_address_default_unique.sql` 增加生成列 `default_user_id = CASE WHEN is_default=1 THEN user_id ELSE NULL END`，在该列上建唯一索引；非默认行都是 NULL，因此每个用户可有多条非默认，但最多一条默认。迁移会把历史重复默认收敛到 id 最大的一条。

**下单为什么存快照不存外键**：
- 订单是交易凭证，地址会被修改或删除，历史订单必须保留当时的收货信息；
- 因此 `orders` 继续存 `receiver_name / receiver_phone / receiver_address` 副本，地址簿只是「快捷填写」；
- 删除地址不影响历史订单，已在 `address-test.ts` 断言。

**`address_id` 兼容**：
- 请求里有 `address_id` → 以地址快照为准，忽略请求里的 `receiver_*`；没有 → 按旧字段校验，老客户端不受影响；
- 地址解析发生在库存闸门与下单事务之前（`resolveReceiver`），避免无效地址先消耗 Redis 占位；
- 用别人的地址 → `404 / 40009`（与不存在同一个错误，不泄露地址是否存在）。

| 问题 | 答法 |
| --- | --- |
| 为什么下单不直接关联 address_id | 地址可变/可删，订单需要不可变快照；也防止改地址影响历史订单与对账 |
| 默认地址会不会有多个 | 同一事务内先清后设 + 用户行锁串行化，数据库生成列唯一索引兜底；迁移先处理历史重复数据 |
| 地址上限怎么保证 | Service 在事务内先锁用户行，再 `COUNT` 校验 20 条上限；同一用户的地址写操作串行化 |
| 删除默认地址怎么办 | 事务内提升最近更新时间的一条；没有剩余地址则暂无默认，下次新建地址会自动默认 |
| 地址接口怎么防越权 | 所有查询/更新都带 `user_id`；删除/编辑/设默认/下单引用别人的地址一律 404，不区分「不存在」和「不是你的」 |

## 21. 优惠券：领取、核销与退回

**场景**：优惠券最容易出三类问题——限量券超发、同一张券被两个订单同时核销、取消后券没退回或重复退回。这里选最简单但正确的模型：满减券、每人每券限领 1 张、下单占用、取消/超时退回、支付后保持已使用。

**表为什么拆两张**：`coupons` 是券模板（面额、门槛、总量、时间窗、启停），`user_coupons` 是用户领取记录。模板的 `issued_count` 是所有用户共享的库存计数；用户券的唯一键 `(user_id, coupon_id)` 保证每人只能领一次，两者职责不同。

**领取并发**：

```sql
UPDATE coupons
   SET issued_count = issued_count + 1
 WHERE id = ? AND status = 1
   AND start_at <= ? AND end_at >= ?
   AND issued_count < total_stock;

INSERT INTO user_coupons (user_id, coupon_id, status, claimed_at) VALUES (?, ?, 0, ?);
```

两句话在同一个事务里：

- 库存 UPDATE 影响 0 行：查模板区分「不存在 / 停发或不在领取窗口 / 确实领完」；
- 插入撞唯一键 `1062`：说明已经领过，整个事务回滚，库存 UPDATE 一起撤销，再返回 `409 / 40012`；
- 因此不需要“先查有没有领过、再查库存”，并发下也不会超发或同一个人领两张。

**下单核销**：

```sql
UPDATE user_coupons
   SET status = 1, order_id = ?, used_at = ?
 WHERE id = ? AND user_id = ? AND status = 0;
```

- 校验归属/未使用/有效期/门槛，由 `user_coupon_id` 定位用户的券，不信任客户端传来的面额；
- 核销放在**订单事务内**，且必须在订单插入之后：写订单金额快照 → CAS 核销；0 行则抛错回滚，库存、Redis 闸门令牌、购物车全部恢复；
- 订单保存 `original_amount / discount_amount / total_amount / coupon_title`，其中 `total_amount` 仍是实付金额，支付回调只核对它，券不影响支付金额校验；
- 幂等重放直接返回原订单，不重新进入核销逻辑，所以不会二次扣券。

**取消/超时退回**：

```sql
UPDATE user_coupons
   SET status = 0, order_id = NULL, used_at = NULL
 WHERE order_id = ? AND status = 1;
```

- 手动取消和超时取消都在订单状态 CAS 成功后、同一事务内调用；
- 只有赢得订单状态 CAS 的一方会执行退回，重复取消/超时消息竞争不会重复退；
- 退回后券仍在有效期内就能再次使用；支付后的订单不能取消，券保持已使用（当前不做支付后退款/退券）。

**停发与过期**：

- 停发只改 `coupons.status`，领取接口的 UPDATE 条件包含 `status=1`，所以未领取的人不能再领；已领取的用户券不受影响，仍可在有效期内使用；
- 过期状态在查询时计算（`status=1` → `used`；`now > end_at` → `expired`；否则 `available`），不需要后台任务把订单或券逐条改成过期；
- 管理端不提供编辑/删除模板：已发出的券规则必须稳定，否则用户手里那张券的面额/门槛会在背后变化。

**为什么不用 Redis 扣券库存**：券的领取量通常远小于秒杀库存，MySQL 条件 UPDATE 已经是权威且不会超发；库存闸门那套 Redis 准入是为了挡热点商品请求，当前没有必要为领券再复制一套。要支持秒杀级领券时，可以按同样 fail-open 思路加 Redis 预扣，MySQL 仍做最终裁决。

**取舍**：只做满减券；不支持分类限制、叠加、转赠、退款退券；这些都能在现有表上扩展，但不影响主链路的正确性。`coupon-test.ts` 共 52 项，覆盖并发领取、重复领取、跨用户/过期券、订单金额、取消退回、支付后已使用、并发用券、停发与幂等重放。

**高频追问**：

| 问题 | 答法 |
| --- | --- |
| 怎么保证每人只领一张 | `uk_user_coupon(user_id, coupon_id)` + 插入失败回滚；即使库存 UPDATE 成功，重复领取也会整体撤销 |
| 怎么防止限量券超发 | 条件 UPDATE 在 MySQL 行锁下原子判断并 +1，不需要先 SELECT 再判断 |
| 同一张券并发下两个订单怎么办 | 订单内 CAS `status=0 → 1`，只有一个事务能成功，另一个 0 行回滚 |
| 为什么取消能退回、支付后不能退 | 当前业务约定：取消/超时视为交易未完成，支付后是已成交；退款退券属于独立退款流程 |
| 为什么停发不把已领取的券作废 | 停发是运营停止发放，不应损害已经领取的用户权益；已领取券按原有效期使用 |
| 为什么过期不做定时任务 | 券是否可用在领取/下单时实时校验，列表状态查询时计算即可；定时改状态只会增加任务和一致性成本 |
| 优惠券状态错误码怎么区分 | 40010 不存在/不属于你、40011 已领完、40012 重复领取、40013 不可用（停发/未开始/过期/已使用）、40014 未达门槛 |



