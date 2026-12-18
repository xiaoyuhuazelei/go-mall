# Mall Web

`go-mall` 的用户商城前端：Vue 3 + TypeScript + Vite + Pinia + Vue Router + Axios。

它复用后端既有接口（含 C1 补齐的收货地址簿、C2 补齐的满减优惠券、C4 补齐的多规格 SKU），不新增收藏、修改个人资料等能力。视觉上使用独立的商城风格：奶油底色、朱红与琥珀点缀、衬线标题、自绘商品封面占位图和移动优先的底部导航，不套用管理后台的 Element Plus 外观。

## 功能

- 首页：主视觉、分类入口、本周精选、新到好物、购物提示
- 分类与搜索：按分类树筛选、关键词搜索、价格区间、排序、分页
- 商品详情：按启用 SKU 选择规格，价格/库存/销量随规格切换，数量选择、加入购物车、立即购买、同分类推荐
- 购物车：选择商品、全选、修改数量、删除、清空、结算清单；不同规格作为独立条目展示 SKU 规格
- 结算下单：优先选择地址簿（默认预选，可切换手动填写），选择可用优惠券并实时预览优惠金额，填写收货人/手机号/地址/备注，带 `Idempotency-Key` 提交订单
- 优惠券：领券中心（库存进度、未开始/已领完/已领取状态）、我的优惠券（可使用/已使用/已过期）、每人限领一张
- 收货地址：地址列表、新增、编辑、删除、设为默认（默认地址在前）
- 订单：订单列表、状态筛选、订单详情、模拟支付、取消、确认收货；展示 SKU 规格快照、商品合计、优惠券冲抵与实付金额
- 账号：注册、登录、个人中心、订单概览、退出登录
- 登录态：JWT 存 `localStorage`；401 自动清理并带着当前地址回到登录页
- 响应式：桌面端完整导航，移动端底部 Tab Bar 与移动搜索

## 环境要求

- Node.js **18.18+**（`vue-tsc` 需要）；仓库本地的 `start-dev` 脚本默认使用 nvm-windows 中的 **22.10.0**
- npm 9+
- 后端 `go-mall` 已启动，默认 `http://127.0.0.1:8080`

> Docker 构建使用 `node:20-alpine`，不依赖宿主机 nvm 版本。

## 本地启动

先启动后端（只启 MySQL/Redis 后 `go run`，或用 Compose 的 `app1`），再启动前端：

```powershell
cd mall-web
npm.cmd install
npm.cmd run dev
```

打开 <http://localhost:5174/>。开发服务器使用根路径 `/`，Vite 会把 `/api` 代理到 `http://127.0.0.1:8080`。

> Windows PowerShell 直接运行 `npm` 可能命中 `npm.ps1`，被执行策略拦截。无需为此修改执行策略：改用 `npm.cmd`，或直接使用下文提供的 `.\start-dev.cmd`（脚本内部固定调用 nvm 目录下的 `npm.cmd`）。

商城没有演示买家账号，可以直接在注册页创建；注册成功后会使用刚创建的账号自动登录。

### nvm-windows：只让当前进程使用 Node 22.10.0

```powershell
cd mall-web

.\start-dev.cmd install         # npm install（首次会生成 package-lock.json）
.\start-dev.cmd                 # npm run dev
.\start-dev.cmd typecheck       # vue-tsc --noEmit
.\start-dev.cmd build           # 类型检查 + 生产构建
.\start-dev.cmd preview         # 预览构建产物

# 如果 22.10.0 不在默认路径，可临时指定 nvm 中已安装的版本
$env:MALL_WEB_NODE_VERSION = '20.19.5'
.\start-dev.cmd
```

脚本只调整当前 PowerShell 进程的 `PATH`，不改 `nvm` 全局选中的版本；首次运行且没有 `node_modules` 时会自动安装依赖。脚本调用的是 Node 目录下的 `npm.cmd`，不会触发 `npm.ps1` 的执行策略检查。也可以直接运行脚本：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\start-dev.ps1 dev
```

### 环境变量

复制 `.env.example` 为 `.env` 后按需修改：

```dotenv
VITE_API_BASE_URL=/api/v1
VITE_API_PROXY_TARGET=http://127.0.0.1:8080
# VITE_BASE_PATH=/mall/
```

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `VITE_API_BASE_URL` | `/api/v1` | 浏览器请求的 API 基地址；生产环境与 Nginx 同源 |
| `VITE_API_PROXY_TARGET` | `http://127.0.0.1:8080` | 本地开发/预览时 `/api` 的代理目标 |
| `VITE_BASE_PATH` | 开发 `/`，生产 `/mall/` | 覆盖 Vite base |

## 常用脚本

```powershell
npm.cmd run dev        # 开发服务器，默认 5174
npm.cmd run typecheck  # vue-tsc 类型检查
npm.cmd run build      # vue-tsc + vite build，产物在 dist/（base /mall/）
npm.cmd run preview    # 预览 dist/，默认 4174，路径 /mall/
```

首轮安装后建议把 `package-lock.json` 一起提交，Docker 构建会自动优先执行 `npm ci`。

## 页面与接口

| 页面 | 路由 | 主要接口 |
| --- | --- | --- |
| 首页 | `/` | `GET /api/v1/products`、`GET /api/v1/categories/tree` |
| 全部商品 | `/products` | `GET /api/v1/products`、`GET /api/v1/categories/tree` |
| 商品详情 | `/products/:id` | `GET /api/v1/products/:id`、`GET /api/v1/products`（推荐） |
| 购物车 | `/cart` | `GET/POST/PUT/DELETE /api/v1/cart*` |
| 确认订单 | `/checkout` | `GET /api/v1/cart`、`GET /api/v1/addresses`、`GET /api/v1/coupons/mine`、`POST /api/v1/orders`（可带 `user_coupon_id`） |
| 我的订单 | `/orders` | `GET /api/v1/orders`、`POST /api/v1/orders/:id/pay`、`POST /api/v1/orders/:id/cancel`、`POST /api/v1/orders/:id/confirm` |
| 订单详情 | `/orders/:id` | `GET /api/v1/orders/:id`、支付、取消、确认收货 |
| 优惠券 | `/coupons` | `GET /api/v1/coupons`、`POST /api/v1/coupons/:id/claim`、`GET /api/v1/coupons/mine` |
| 收货地址 | `/account/addresses` | `GET/POST /api/v1/addresses`、`PUT/DELETE /api/v1/addresses/:id`、`PATCH /api/v1/addresses/:id/default` |
| 登录/注册 | `/login`、`/register` | `POST /api/v1/auth/login`、`POST /api/v1/users` |
| 个人中心 | `/account` | `GET /api/v1/profile`、`GET /api/v1/orders`（聚合订单数），入口到地址簿与优惠券 |

说明：

- 前端只调用后端接口，不直接访问数据库/缓存；地址簿接口随 C1 在后端补齐，满减优惠券接口随 C2 在后端补齐，多规格 SKU 接口随 C4 补齐；
- 商品详情按默认/首个启用 SKU 预选，加购和立即购买传 `sku_id`；同一商品不同规格在购物车中是独立条目，订单明细以下单时的 SKU 规格/编码为快照；
- 订单列表接口目前不返回商品明细，列表页展示订单号、状态、实付金额、优惠信息和收货信息，商品明细在订单详情页查看；
- 下单时前端生成 `Idempotency-Key` 并暂存在 `sessionStorage`，同一标签页刷新后仍会复用；下单成功后清除，重复请求由后端返回同一订单；
- 选中地址簿地址时只提交 `address_id`（同时附带快照字段，后端以地址为准）；手动填写时才使用 `sessionStorage` 结算草稿回填；
- 结算页只拉取 `state=available` 的用户券并默认不选券；门槛不足的券在下拉框禁用，优惠金额仅做前端预览，最终金额、门槛与核销由后端事务再次校验；下单失败时错误码会清理失效券选择并刷新券列表；
- 商品 `cover_url` 为空时使用自绘封面占位图；购物车、订单明细缺少分类/封面字段时同样使用占位图。

## 生产构建与部署

本地 Compose 演示默认显式开启模拟支付按钮；正式构建需同时关闭后端接口和前端按钮：`payment.mock_pay_enabled=false`、`VITE_MOCK_PAY_ENABLED=false`。

```powershell
# 本地演示：从仓库根目录执行，Compose 默认打开模拟支付
# 在仓库根目录执行
docker compose -f deploy/docker-compose.yml up -d --build --remove-orphans

# 生产静态构建示例：从 mall-web 目录执行
$env:VITE_MOCK_PAY_ENABLED = "false"
npm.cmd run build
```

部署链路：

> CI 会在 Node 20 上执行 `npm ci`、`npm run typecheck` 和 `npm run build`；本地开发/构建仍只需要 Node 18.18+。

```text
mall-web 源码
  └─ mall-build（一次性 Node 20 构建任务，生产 base=/mall/）
       └─ 写入命名卷 mall-dist
            └─ 独立 nginx 网关只读挂载到 /usr/share/nginx/html/mall
```

- `mall-web/Dockerfile` 的 `builder` 阶段只负责生成 `/app/dist`，最终仍由共享的 Nginx 提供静态文件和 `/api/` 反向代理；
- `mall-build` 构建完成后退出，不作为常驻容器；运行时仍然只有一个 Nginx 容器；
- 访问地址：<http://127.0.0.1:8088/mall/>；
- `/mall/` 使用 history 路由，Nginx 已配置 `try_files ... /mall/index.html` 回退；
- 修改商城源码后重新执行 `docker compose ... up -d --build`；
- 修改 Nginx 配置的替换、校验与热加载方法见 [deploy/nginx/README.md](../deploy/nginx/README.md)。

## 目录结构

```text
mall-web/
├─ src/
│  ├─ api/            Axios 实例与按领域拆分的接口
│  ├─ components/     商品卡、商品占位图、页头页脚、Toast、分页等
│  ├─ router/         路由与登录守卫
│  ├─ stores/         auth / cart / toast
│  ├─ styles/         全局设计变量与基础样式
│  ├─ types/          API 类型与路由 meta 扩展
│  ├─ utils/          价格/日期格式化、会话、幂等键、结算草稿
│  └─ views/          首页、商品、购物车、结算、优惠券、订单、登录注册、个人中心
├─ public/favicon.svg
├─ Dockerfile         构建阶段使用；Nginx 不在该镜像中
├─ start-dev.cmd      本地 Node 22.10.0 启动包装器
└─ start-dev.ps1
```
