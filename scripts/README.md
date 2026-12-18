# 脚本使用说明

本目录是接口测试脚本（TypeScript + ts-node），**兼容 Node 14**。

`db-init.ts` 默认按文件名顺序导入 schema/幂等迁移和演示 seed；加 `--no-seed` 可跳过手动导入时的 `004_seed.sql`、`008_admin_seed.sql`，用于已有数据卷的预发/临时库。注意：空 Docker 数据卷首次启动时，MySQL entrypoint 会自动执行挂载目录中的全部 SQL，`--no-seed` 无法影响该过程。该脚本没有 migration version/rollback，不是正式生产迁移工具；生产应使用 goose/golang-migrate/Atlas 等，并使用 migration-only 部署。

CI 在 Node 20 上仅执行 `npm ci && npm run typecheck`；依赖 MySQL/Redis/RocketMQ 的 E2E 需要按本文档在本机启动服务后执行。另外，Compose 演示默认关闭 RocketMQ，超时链路会走扫表兜底；要验证 MQ 消费路径需按根 README 单独启用并配置 broker 广播地址。

## 环境要求

| 项 | 要求 |
| --- | --- |
| Node | ≥ 14（当前验证版本 v14.21.3） |
| 依赖 | 首次使用需 `npm install`（ts-node / typescript / @types/node） |
| MySQL | `mall-mysql` 容器在运行（`docker compose -f deploy/docker-compose.yml up -d`） |
| Redis | `mall-redis` 容器在运行；缓存断言依赖它，未启动时 `X-Cache` 恒为 MISS 会导致失败 |
| 服务 | 商城服务已启动，默认 `http://127.0.0.1:8080` |

---

## 一、完整命令（按顺序复制）

```powershell
# ① 启动服务（另开一个终端窗口，保持运行）
go run ./cmd/api -config config/config.yaml

# ② 进入脚本目录并安装依赖（只需执行一次）
cd scripts
npm install

# ③ 建表：启动容器 + 按序导入 deploy/sql/*.sql（幂等，可重复执行）
npx ts-node --transpile-only db-init.ts

# ④ 冒烟测试：注册→登录→鉴权→分类→商品→缓存→上下架→购物车→下单→支付→发货→确认收货→取消→清理
npx ts-node --transpile-only smoke.ts

# ⑤ 多规格 SKU：创建/校验/默认规格/按 SKU 加购下单/取消释放/支付确认/停用/公开与管理端可见性
npx ts-node --transpile-only sku-test.ts

# ⑥ 优惠券：领取并发、下单核销、取消退回、停发与幂等重放
npx ts-node --transpile-only coupon-test.ts

# ⑦ 支付回调：签名校验、金额校验、重复回调幂等
npx ts-node --transpile-only pay-test.ts

# ⑧ 收货地址：CRUD、默认切换、越权、地址快照
npx ts-node --transpile-only address-test.ts

# ⑨ 用户收藏：幂等收藏、并发唯一键、分页、隔离与软删除边界
npx ts-node --transpile-only favorite-test.ts
```

期望最后一行输出：

```text
全部通过：N 项检查
```

> N 随脚本演进变化：smoke 当前 82 项、coupon-test 52 项、pay-test 17 项、address-test 24 项；sku-test、favorite-test 的断言数每次运行结束时打印。

> **管理接口需要管理员角色**。smoke / sku-test / load / idem-test / pay-test / address-test / coupon-test / favorite-test 会用 `docker exec` 执行
> `UPDATE users SET role=1 WHERE username='...'` 给自己注册的卖家账号授权（生产由运维执行同样的 SQL）。
> 所以脚本机器上要能访问 MySQL 容器；容器名/账号密码可用 `--mysql-container`、`--mysql-user`、
> `--mysql-password`、`--mysql-db` 调整，默认 `mall-mysql` / `root` / `123456` / `mall`。

---

## 二、常用变体

```powershell
# 服务不在默认地址
npx ts-node --transpile-only smoke.ts --base-url http://127.0.0.1:9090

# 指定测试账号密码（默认 123456）
npx ts-node --transpile-only smoke.ts --password 123456

# 跑完保留测试数据，方便切到数据库里看
npx ts-node --transpile-only smoke.ts --keep-data

# 指定容器名 / root 密码
npx ts-node --transpile-only db-init.ts --container mall-mysql --root-password 123456

# 只导入 schema/迁移，不导入演示商品和演示管理员（生产/预发使用）
npx ts-node --transpile-only db-init.ts --no-seed

# 脚本授予管理员用的 MySQL 连接（默认 mall-mysql / root / 123456 / mall）
npx ts-node --transpile-only smoke.ts --mysql-container mall-mysql --mysql-password 123456
```

## 三、npm script 简写

```powershell
cd scripts
npm run db:init      # 等价于 npx ts-node --transpile-only db-init.ts
npm run smoke        # 等价于 npx ts-node --transpile-only smoke.ts
npm run sku-test     # 多规格 SKU：按规格库存、订单快照、停用与兼容接口
npm run mq-test      # 等价于 npx ts-node --transpile-only mq-test.ts
npm run idem-test    # 幂等键：并发同 key 只生成一笔订单
npm run ratelimit-test  # 限流：burst 之后返回 429
npm run pay-test     # 支付回调：验签、金额校验、重复回调幂等
npm run address-test # 收货地址：CRUD、默认切换、越权、地址快照
npm run coupon-test  # 优惠券：并发领取、下单核销、取消退回、停发与幂等重放
npm run favorite-test # 用户收藏：幂等、并发唯一键、分页、隔离与软删除边界
npm run reset -- --yes   # 清库（数据库 + Redis + RocketMQ）
npm run typecheck    # tsc --noEmit，做完整类型检查
```

---

## 四、退出码

| 码 | 含义 | 处理 |
| --- | --- | --- |
| 0 | 全部断言通过 | — |
| 1 | 有 FAIL 断言 | 看红色失败项与响应体 |
| 2 | 服务不可用（smoke）/ 没装 docker（db-init） | 先启动服务或 Docker Desktop |

## 五、常见问题

| 现象 | 原因 | 处理 |
| --- | --- | --- |
| `服务不可用`（exit 2） | Go 服务没启动 | 跑第 ① 步 |
| 创建分类返回 500 | `categories` 表不存在 | 跑第 ③ 步 |
| `Unknown file extension ".ts"` 之类 | 直接用了 `node xxx.ts` | 改用 `npx ts-node --transpile-only xxx.ts` |
| 类型报错（TSxxxx） | @types 版本差异 | 用 `--transpile-only` 跳过；或 `npm run typecheck` 定位 |
| `EADDRINUSE :8080` | 旧进程占用端口 | `netstat -ano \| findstr :8080` 找到 PID 后 `taskkill /PID <pid> /F` |
| docker 报错 | Docker Desktop 未启动 | 启动后重跑第 ③ 步 |

> 若本目录下还残留 `db-init.ps1` / `smoke.ps1`（旧 PowerShell 版本），可直接删除，现以 `.ts` 为准。

---

## 六、并发压测（验证防超卖）

```powershell
# 默认：10 个并发用户抢 5 件库存
npx ts-node --transpile-only load.ts

# 自定义：20 个并发抢 5 件
npx ts-node --transpile-only load.ts --concurrency 20 --stock 5

# 或者
npm run load
```

脚本会：建分类 → 建商品（指定库存）→ 上架 → 注册 N 个买家并各自加购 1 件 →
**N 个请求同时下单** → 断言：

- 成功数 = `min(并发数, 库存)`
- 最终库存 = 初始库存 − 成功数
- 库存没有被扣成负数（未超卖）
- 没有非预期错误

期望输出：

```text
== 结果
   耗时:         87 ms
   成功下单:     5
   库存不足:     5
   其他失败:     0
   最终库存:     0
   PASS 成功数应等于 min(并发, 库存) = 5
   PASS 最终库存应等于 初始库存 - 成功数 = 0
   PASS 库存没有被扣成负数（未超卖）
   PASS 没有出现非预期错误

压测通过：库存一致，未发生超卖
```

> 这个结论来自 `UPDATE product_skus SET stock = stock - ?, locked_stock = locked_stock + ? WHERE id = ? AND status = 1 AND stock >= ?` 的单条原子更新（旧接口商品自动对应默认 SKU），
> 不是「先查再改」。如果改成先 SELECT 再 UPDATE，把 `--concurrency` 调到 20 就能稳定复现负库存。

---

## 七、订单超时取消测试（RocketMQ 延迟消息 + 扫表兜底）

必须先把 `config/config.yaml` 的 `order.timeout` 调成 `1m` 并重启服务，否则默认 30 分钟等不起。

```powershell
npx ts-node --transpile-only mq-test.ts
# 或者
npm run mq-test
```

完整跑一遍约 **2.5 分钟**（超时取消 ~65s + 支付场景再等 ~75s）。想快一点：

```powershell
# 跳过「支付后不被误取消」场景，只测超时取消（约 70 秒）
npx ts-node --transpile-only mq-test.ts --skip-pay

# 指定商品 / 自定义预期耗时
npx ts-node --transpile-only mq-test.ts --product-id 1 --expect 65 --max-wait 180
```

脚本断言：

| 阶段 | 断言 |
|---|---|
| 下单 | 订单 `status=0`；`stock` 减少 2；`sales` 不变 |
| 超时 | 订单变 `status=2`；耗时落在 `0.7×expect ~ max-wait`；`stock` 恢复；`sales` 仍不变 |
| 幂等 | 再次取消返回 `409 / 40006`；库存没有被重复加回 |
| 支付 | 立即支付后 `status=1`；等过一个超时周期仍是 `status=1`；`sales +1`、`stock` 不恢复 |

期望输出（节选）：

```text
== 4. 等待自动取消（预期约 65s）
  PASS  订单被自动取消（status=2）
  PASS  取消耗时在合理区间（62.4s）
  PASS  库存已恢复
== 5. 重复取消不会重复加库存
  PASS  再次取消被拒绝 [HTTP 409 / code 40006]
===
检查 17 项，失败 0 项：超时取消链路正常
```

失败时的排查方向见脚本结尾打印的提示：订单不取消先看启动日志里有没有「订单超时扫描已启动」；
出现「发送订单超时消息失败」说明 RocketMQ 没起来，此时走扫表兜底，取消会晚 10 秒左右但不应失败。

---

## 八、下单幂等键测试（idem-test.ts）

```powershell
cd scripts
npx ts-node --transpile-only idem-test.ts
```

前置：`db-init.ts` 已执行（含 `006_order_idempotency.sql`），服务已启动。

断言：

| 场景 | 预期 |
| --- | --- |
| 同一 `Idempotency-Key` 并发 10 次下单 | 只生成 1 笔订单，库存只减 1，其余返回 `409 / 40008` |
| 同 key 串行重放 | 返回同一 `order_id`，库存不再变化 |
| key 含非法字符 | 400（参数错误） |

手工验证：

```powershell
curl -X POST http://127.0.0.1:8080/api/v1/orders `
  -H "Authorization: Bearer <token>" `
  -H "Idempotency-Key: 6f1c2b9e-..." `
  -H "Content-Type: application/json" `
  -d '{"cart_item_ids":[1],"receiver_name":"张三","receiver_phone":"13800000000","receiver_address":"测试地址"}'
```

重复执行同一条 curl（key 不变）应返回同一个订单 id。

## 九、清库（数据库 + Redis + RocketMQ）

不可撤销操作，默认只打印计划，**必须加 `--yes` 才执行**：

```powershell
cd scripts
npx ts-node --transpile-only reset.ts          # 只看计划，不执行
npx ts-node --transpile-only reset.ts --yes    # 真正清库

# 或者
npm run reset -- --yes
```

清什么：

| 目标 | 动作 |
| --- | --- |
| MySQL | 按 `order_items → orders → cart_items → user_coupons → coupons → user_addresses → product_skus → products → categories → users` 顺序 `TRUNCATE`（`--keep-users` 保留用户） |
| Redis | `SCAN` + `UNLINK` 删除 `mall:*`；`--flush-redis` 改为整库 `FLUSHDB` |
| RocketMQ | 删除业务 topic、`%RETRY%` 重试 topic、消费组 → 重建 topic → 位点重置到当前时间 |

常用参数：

| 参数 | 作用 |
| --- | --- |
| `--yes` | 确认执行（不加只打印计划） |
| `--keep-users` | 保留 `users` 表，其余业务表照常清理 |
| `--flush-redis` | Redis 整库 flush，而不是只删 `mall:*` |
| `--skip-redis` / `--skip-mq` / `--skip-mysql` | 跳过对应组件 |
| `--mysql-container` / `--redis-container` / `--broker-container` | 容器名，默认 `mall-mysql` / `mall-redis` / `mall-rocketmq-broker` |
| `--namesrv` | 默认 `namesrv:9876`（broker 容器内可达的地址） |
| `--topic` / `--group` / `--key-prefix` | 默认与 `config.yaml` 一致 |

执行后：

```text
=== 完成
  表:     9
  Redis:  37
  MQ:     5 条命令成功
```

注意：

1. **服务不用停**。清完后 Redis 里没有库存门槛 key，前几笔下单会 fail-open 直连 MySQL，对账任务会在一分钟内重新预热；
2. 已调度但**未到期**的延迟消息无法通过删 topic 清掉（它们在 `SCHEDULE_TOPIC_XXXX`），到点后对应订单已不存在，消费者直接确认忽略，不会报错；
3. 只在本地开发/演示环境使用，不要指向线上库。

MQ 部分全部失败时，脚本会打印完整报错和排查命令。先确认 `mqadmin` 是否存在：

```powershell
docker exec mall-rocketmq-broker sh -c "command -v mqadmin; ls /home/rocketmq/rocketmq-4.9.7/bin/mqadmin"
```

存在但执行报错，就手动跑一条看真实输出（RocketMQ 的错误有时打在 stdout 而不是 stderr）：

```powershell
docker exec mall-rocketmq-broker sh -c "mqadmin deleteTopic -n namesrv:9876 -c DefaultCluster -t mall_order_timeout; echo EXIT=$?"
```

## 十、接口限流测试（ratelimit-test.ts）

```powershell
cd scripts
npx ts-node --transpile-only ratelimit-test.ts
```

前置：服务已启动，且 `ratelimit.enabled=true`。

断言：

| 场景 | 预期 |
| --- | --- |
| 登录连续尝试 `login_burst + 3` 次 | 前 `login_burst` 次放行（401），之后 `429 / 10005` |
| 429 响应 | 带 `Retry-After`，`X-RateLimit-Remaining: 0` |
| 下单连续 `order_burst + 30` 次并发请求（空购物车） | 至少放行 `order_burst` 次，其余 429 |
| 另一个用户下单 | 不受影响（限流按用户） |

脚本参数需与配置一致，改过配置就带上：

```powershell
npx ts-node --transpile-only ratelimit-test.ts --login-burst 10 --order-burst 50 `
  --login-rate 5 --order-rate 20
```

说明：

1. 登录限流按 **IP**，本机测试都算 `127.0.0.1` 一个桶。脚本开始前会等 `burst / rate + 1.5s` 让桶回满，
   所以跑之前别手动狂点登录，否则第一次断言可能是 429；
2. 下单测试用的是「必然业务失败」的空购物车请求（`cart_item_ids: [999999]`），只验证限流计数，不会产生订单数据；
3. 整轮大约 10 秒，主要花在等两个桶回满。

---

## 十一、支付回调测试（pay-test.ts）

模拟支付网关回调，验证「签名、金额、幂等」三件事：

```powershell
cd scripts
npx ts-node --transpile-only pay-test.ts
```

前置：服务已启动；脚本会用 `docker exec` 给卖家授管理员（创建商品用），
并需要 `--callback-secret` 与 `config.yaml` 的 `payment.callback_secret` 一致（默认 `mall-dev-pay-secret`）。

断言（共 17 项）：

| 场景 | 预期 |
| --- | --- |
| 错误密钥签名 | `401 / 50001`，订单仍待支付 |
| 时间戳超过 `max_skew`（1 小时前） | `401 / 50001`，按重放拒绝 |
| 报文被篡改但沿用原签名 | `401 / 50001` |
| 金额与订单不一致（0.01 vs 12.50） | `400 / 50002`，订单仍待支付 |
| 合法成功回调 | `200`，订单变已支付并写入 `paid_at` |
| 支付后可售库存 | 保持不变（下单时已扣，支付只做 locked→sales） |
| 同一报文重复回调 | `200`，库存不重复确认（幂等） |
| 管理员发货（1→3）后收到延迟回调 | 仍 `200` 幂等成功（已发货/已完成也属于已支付） |
| 未知订单号 | `404 / 40003` |
| 已取消订单收到支付成功 | `409 / 40006` |

说明：

1. 签名是 `hex(HMAC-SHA256(secret, timestamp + "." + rawBody))`，时间戳放请求头 `X-Pay-Timestamp`，
   签名放 `X-Pay-Signature`；必须先签原始字节，否则 JSON 重新序列化后无法验签；
2. 重复回调返回 200 是刻意的：网关重试是常态，只有「已取消订单收到支付成功」才返回错误，留给人工/退款流程；
3. 改过配置就跑：

```powershell
npx ts-node --transpile-only pay-test.ts --callback-secret "your-secret"
```

---

## 十二、收货地址测试（address-test.ts）

覆盖地址簿 CRUD、默认地址规则、越权隔离与下单地址快照：

```powershell
cd scripts
npx ts-node --transpile-only address-test.ts
```

前置：已执行 `db-init.ts`（会自动导入 `009_user_address.sql`）、服务已启动；
脚本会用 `docker exec` 给卖家授管理员（创建商品用），跑完清理测试商品/分类与地址。

断言（共 24 项）：

| 场景 | 预期 |
| --- | --- |
| 未登录访问地址列表 | `401 / 10003` |
| 手机号格式错误 / 缺少详细地址 | `400 / 10001` |
| 创建第一条地址 | 自动成为默认 |
| 创建第二条并指定默认 | 旧默认被取消，列表默认地址在前 |
| `PATCH .../default` 切换默认 | 列表顺序与默认标记更新 |
| 编辑当前默认地址且 `is_default=false` | 默认身份保留；编辑内容生效 |
| 批量创建到 20 条后再建第 21 条 | `400 / 10001` |
| 编辑/设默认/删除别人的地址 | `404 / 40009` |
| 不传 `address_id` 也不传 `receiver_*` 下单 | `400 / 10001` |
| 用别人的 `address_id` 下单 | `404 / 40009` |
| 用地址下单（请求里故意带错误 `receiver_*`） | 收货信息来自地址快照 |
| 删除默认地址 | 剩余地址中最近更新的一条被提升为默认 |
| 删除地址后查询历史订单 | 收货快照不变 |

说明：

1. `is_default` 在编辑接口里只表示「设为默认」；传 `false` 不会取消默认，避免用户陷入「没有默认地址」状态；
2. 地址保存为订单快照而不是外键：修改/删除地址都不影响历史订单；
3. 前端地址管理页在 `/mall/` 的「个人中心 → 收货地址」，结算页会预选默认地址，也可切换为手动填写。

---

## 十三、优惠券测试（coupon-test.ts）

覆盖满减券领取、下单核销、取消退回与停发语义：

```powershell
cd scripts
npx ts-node --transpile-only coupon-test.ts
```

前置：已执行 `db-init.ts`（会自动导入 `010_coupon.sql`）、服务已启动；脚本会用 `docker exec` 给卖家授管理员，并创建两个测试买家。

断言（共 52 项）：

| 场景 | 预期 |
| --- | --- |
| 未登录访问领券列表/我的优惠券 | `401 / 10003` |
| 普通用户创建优惠券 | `403 / 10004` |
| 发放总量 0 / 门槛不大于面额 / 非法时间格式 | `400 / 10001` |
| 管理端创建满减券 | 金额、门槛、库存、状态与 `claimed=false` 正确 |
| 领取与重复领取 | 首次成功；同一用户再次领取 `409 / 40012`，第二个用户可领 |
| 未开始/已过期券领取与使用 | `400 / 40013` |
| 并发领取库存为 1 的券 | 只有一人成功，另一人 `409 / 40011`，`issued_count` 恰好为 1 |
| 我的优惠券状态 | 可用 / 已过期分别计算；支付后为已使用 |
| 未达门槛 / 别人的券 / 已使用券下单 | 分别 `400 / 40014`、`404 / 40010`、`400 / 40013` |
| 达到门槛使用优惠券下单 | 订单记录 `original_amount/discount_amount/total_amount/coupon_title` 快照 |
| 取消使用优惠券的订单 | 券退回为可用，订单再次使用成功 |
| 支付后 | 券保持已使用；已使用的券不能再次下单 |
| 并发使用同一张券下两单 | 只有一单成功，另一单 `400 / 40013`，券只绑定胜出的订单 |
| 管理端停发 | 未领取用户不能再领；已领取用户仍可下单；取消后仍退回为可用 |
| 管理端按 `status=0` 筛选 | 只返回停发券 |
| 带 `Idempotency-Key` 下单并重放 | 返回同一笔订单，优惠券不重复核销 |

说明：

1. 脚本会停发本次创建的全部优惠券、取消自己创建的待支付订单，并删除测试商品/分类；
   已支付订单、用户券与券模板会保留（模板已停发，不影响用户端领券列表）；
2. 需要快速理解规则时，重点看三条 SQL：`coupons.issued_count` 条件更新、`user_coupons` 唯一键、`orders` 事务内的用户券 CAS 核销；
3. 优惠券测试不依赖 RocketMQ；并发断言用 `Promise.all` 同时发请求。

---

## 十四、用户收藏测试（favorite-test.ts）

覆盖收藏接口的幂等、并发唯一键、分页、用户隔离与商品生命周期边界：

```powershell
cd scripts
npx ts-node --transpile-only favorite-test.ts
```

前置：已执行 `db-init.ts`（会自动导入 `012_user_favorite.sql`）、服务已启动；
脚本会用 `docker exec` 给卖家授管理员，并创建两个测试买家与四个测试商品。

| 场景 | 预期 |
| --- | --- |
| 未登录访问收藏列表 / 收藏 / 状态 / 取消 | 全部 `401 / 10003` |
| `product_id=0` 或缺少字段 | 全部 `400 / 10001` |
| 收藏 / 状态查询不存在的商品 | `404 / 30005` |
| 首次收藏 / 重复收藏 | 成功；数据库只有一行 |
| 收藏列表 | 返回分页信息、当前商品字段与已下架商品 |
| 收藏列表顺序 | 新收藏在前（`created_at`、`id` 倒序） |
| 分页 | `page/size/total` 正确，第二页只返回剩余项 |
| 8 个并发重复收藏 | 全部成功；数据库只落一行 |
| 两个用户收藏同一商品 / 互相取消 | 各自列表不受影响 |
| 取消收藏 / 重复取消 | 成功；状态变为 `false` |
| 取消后重新收藏 | 生成新的收藏记录 id |
| 商品软删除后 | 从收藏列表消失，总数减少 |
| 软删除商品的状态查询 / 再次收藏 | 分别 `404 / 30005` |
| 取消软删除商品的孤儿收藏 | 幂等成功，返回 `favorited=false` |

说明：

1. `user_favorites` 的 `uk_user_product(user_id, product_id)` 是并发重复收藏的唯一兜底；
   收藏通过 GORM `OnConflict DoNothing` 幂等插入，取消直接物理删除；
2. 收藏列表读取商品当前信息，不存价格/名称快照；已下架商品仍保留，软删除商品通过 `JOIN products` 排除；
3. 商品详情页的 `GET /favorites/:product_id/status` 与 `POST /favorites` 都会检查商品是否仍存在；
   取消收藏不检查商品，因此可清理商品删除后遗留的收藏记录；
4. 脚本结束会删除测试商品、分类与收藏记录；测试用户和软删除商品行会保留，避免污染可重复运行。
