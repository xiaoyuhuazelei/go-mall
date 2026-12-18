# Mall Admin

与 `go-mall` 后端配套的管理后台：Vue 3 + TypeScript + Vite + Element Plus + Pinia。

管理后台不改变原有 C 端接口语义，只补充管理员专用读取接口、用户角色/状态管理接口、优惠券管理接口，以及仪表盘聚合接口。

## 功能

- 登录：仅 `role=1` 的管理员可以进入，普通用户即使登录成功也会被前端和接口双重拒绝
- 数据概览：用户/商品/订单统计、销售额、今日数据、订单状态分布、最近订单、快捷入口
- 商品管理：关键词/分类/状态筛选，聚合起售价与可售库存展示，新增、编辑、上下架、删除；商品表单维护 SKU 表格（编码、规格、售价、库存、默认、启停，最多 20 个）
- 分类管理：最多 3 级分类树，新增、编辑、移动父分类、启停、删除
- 订单管理：订单列表、状态筛选（待支付/已支付/已发货/已完成/已取消）、发货、详情抽屉、商品快照明细（含 SKU 规格/编码），详情展示优惠券冲抵
- 优惠券管理：优惠券列表、关键词/启用状态筛选，创建满减券（面额、门槛、总量、领取时间窗），停发/恢复发放；停发只阻止新领取，已领取的券仍可使用
- 用户管理：用户筛选、启用/禁用、授予/取消管理员角色
- 防护：当前登录管理员不能在界面上禁用或降级自己，后端同样做保护
- 会话：token 存 `localStorage`，401 自动清理并跳转登录页

> 商品列表的售价/库存是 SKU 聚合值；编辑弹窗按 SKU 表格提交，至少保留一个启用规格，默认 SKU 必须启用。

## 环境要求

- Node.js **18.18+**（Docker 构建使用 Node 20）
- npm 9+
- 后端 `go-mall` 已启动，默认 `http://127.0.0.1:8080`

> 仓库里根目录的端到端测试脚本仍兼容 Node 14；本管理后台使用了 `vue-tsc`，需要 Node 18+。

## 本地启动

### 1. 准备数据库

`deploy/sql/008_admin_seed.sql` 会创建演示管理员：

- 用户名：`admin`
- 密码：`Admin@123456`

Docker 首次初始化数据卷时会自动执行该脚本。已有数据库需要手动执行：

```powershell
Get-Content deploy/sql/008_admin_seed.sql -Raw |
  docker exec -i mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456
```

也可以不使用演示管理员，把任意已注册用户的 `role` 改为 `1`：

```sql
UPDATE mall.users SET role = 1 WHERE username = 'alice';
```

> 注册接口永远只创建普通用户；管理员角色只能通过数据库或管理员后台授予。

### 2. 启动后端

```powershell
go run ./cmd/api -config config/config.yaml
```

### 3. 启动管理后台

```powershell
cd admin
npm.cmd install
npm.cmd run dev
```

打开 <http://localhost:5173>，使用上面的管理员账号登录。

> 本地开发服务器使用根路径 `/`；生产构建默认以 `/admin/` 为 base，方便由 Nginx 网关托管。

### nvm-windows：不切换全局版本，使用 Node 22.10.0 启动

如果本机 `nvm list` 当前是 Node 14，但已经安装了 `22.10.0` 或 `20.19.5`，可以用项目自带脚本。脚本只在当前进程把目标 Node 放到 `PATH` 最前面，不会修改 `nvm` 的全局选中版本。

```powershell
cd admin

# 启动开发服务器（默认使用 22.10.0）
.\start-dev.cmd

# 也可以执行其他 npm 脚本
.\start-dev.cmd typecheck
.\start-dev.cmd build
.\start-dev.cmd preview

# 如果 22.10.0 路径不同，可临时指定 nvm 中已安装的其他版本
$env:MALL_ADMIN_NODE_VERSION = '20.19.5'
.\start-dev.cmd
```

脚本会优先使用环境变量 `NVM_HOME`，否则回退到 `%APPDATA%\nvm`。首次运行且没有 `node_modules` 时会自动执行 `npm install`。脚本固定调用 `npm.cmd`；如果直接运行 `npm` 时提示 `npm.ps1` 被执行策略拦截，改用 `npm.cmd run ...` 即可，不需要修改执行策略。如果 PowerShell 执行策略禁止直接运行 `.ps1`，请使用上面的 `.cmd` 包装器；也可以显式绕过：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\start-dev.ps1 dev
```

Vite 开发服务器默认把 `/api` 代理到 `http://127.0.0.1:8080`，可在 `.env` 中覆盖：

```dotenv
VITE_API_BASE_URL=/api/v1
VITE_API_PROXY_TARGET=http://127.0.0.1:8080
```

## 常用脚本

```powershell
npm.cmd run dev        # 开发服务器，默认 5173（根路径）
npm.cmd run typecheck  # vue-tsc 类型检查
npm.cmd run build      # 类型检查 + 生产构建，产物在 dist/（base /admin/）
npm.cmd run preview    # 预览 dist/（默认路径 /admin/）
```

## 页面与接口

| 页面 | 路由 | 主要接口 |
| --- | --- | --- |
| 登录 | `/login` | `POST /api/v1/auth/login`、`GET /api/v1/profile` |
| 数据概览 | `/dashboard` | `GET /api/v1/admin/dashboard` |
| 商品管理 | `/products` | `GET /api/v1/admin/products`（返回全部 SKU），商品 CRUD（创建/更新传 `skus`）、`PATCH /api/v1/products/:id/status` |
| 分类管理 | `/categories` | `GET /api/v1/categories/tree`，分类 CRUD |
| 订单管理 | `/orders` | `GET /api/v1/admin/orders`、`GET /api/v1/admin/orders/:id`、`POST /api/v1/admin/orders/:id/ship` |
| 优惠券管理 | `/coupons` | `GET /api/v1/admin/coupons`、`POST /api/v1/admin/coupons`、`PATCH /api/v1/admin/coupons/:id/status` |
| 用户管理 | `/users` | `GET /api/v1/users`、`PATCH /api/v1/users/:id/status`、`PATCH /api/v1/users/:id/role` |

管理端读取接口统一由 `RequireAdmin` 中间件保护。角色不写入 JWT，而是在每次请求中查库校验，所以授予/取消管理员、禁用账号会立即生效。

## 生产构建与部署

```bash
npm run build
```

CI 会在 Node 20 上执行 `npm ci`、`npm run typecheck` 和 `npm run build`；本地构建仍只需要 Node 18.18+。

`vite build` 产物在 `dist/`，是纯静态文件，生产构建默认使用 `/admin/` 作为 base。管理后台不再把 Nginx 打进自己的镜像，也不作为常驻容器运行。Compose 中的部署链路是：

1. `admin-build`：一次性 Node 20 构建任务，执行 `npm ci` 和 `npm run build`，把生产 base 为 `/admin/` 的 `dist` 写入共享卷 `admin-dist` 后退出；
2. `mall-build`：另一个一次性 Node 20 构建任务，把 `mall-web/` 生产 base 为 `/mall/` 的 `dist` 写入共享卷 `mall-dist` 后退出；
3. `nginx`：独立的 `nginx:1.27-alpine` 网关容器，只读挂载 `admin-dist` 与 `mall-dist`，同时提供 `/admin/`、`/mall/`、`/api/` 三个路径；
4. 管理后台、用户商城前端和真实客户端共用该网关的 `/api/` 入口；用户商城源码见 [mall-web/README.md](../mall-web/README.md)。

从旧版 Compose（`admin` 服务内置 Nginx）升级时，先删除旧的 `mall-admin` 容器以释放 8088；新环境可忽略：

```powershell
docker rm -f mall-admin
```

启动/更新完整栈：

```powershell
# 在仓库根目录执行
docker compose -f deploy/docker-compose.yml up -d --build --remove-orphans
```

打开 <http://127.0.0.1:8088/admin/>（网关根路径会跳转到 `/mall/`）。

Nginx 配置在 `deploy/nginx/nginx.conf`；配置替换、完整主配置的挂载方式，以及用户商城前端和客户端的接入说明见 [deploy/nginx/README.md](../deploy/nginx/README.md)。

客户端 API 基址示例：`http://<gateway-host>:8088/api/v1`。

本地开发和 `npm run build` 仍只需要 Node 18.18+；Compose 的 Docker 构建统一使用 Node 20，不依赖宿主机 nvm 版本。如果脱离 Compose 部署，需要自行把生产构建产物交给独立的 Nginx 网关，并确保构建 base 与实际访问路径一致（当前为 `/admin/`，可用 `VITE_BASE_PATH` 覆盖）；参考 [deploy/nginx/README.md](../deploy/nginx/README.md)。不要再用旧方式把 Nginx 打进 admin 镜像。

## 目录结构

```text
admin/
├─ src/
│  ├─ api/           # Axios 封装与接口函数
│  ├─ components/    # PageHeader、商品/分类表单弹窗
│  ├─ layouts/       # 后台侧边栏与顶栏布局
│  ├─ router/        # 路由与登录/管理员守卫
│  ├─ stores/        # Pinia 会话状态
│  ├─ styles/        # 主题变量与 Element Plus 视觉覆盖
│  ├─ types/         # 接口与路由类型
│  ├─ utils/         # 会话、格式化、状态字典
│  └─ views/         # 登录、概览、商品、分类、订单、优惠券、用户、404
├─ Dockerfile        # 只构建静态资源，不包含 nginx 运行阶段
├─ start-dev.cmd     # Windows 一键启动：当前进程使用 nvm 的 Node 22.10.0
├─ start-dev.ps1
├─ vite.config.ts
└─ package.json
```

## 安全说明

- 演示管理员只用于本地联调/作品展示，生产环境请删除 `008_admin_seed.sql`，或首次登录后立即修改密码。
- 管理后台使用与 C 端相同的 JWT；后端每次请求检查 `role=1` 和用户状态，前端隐藏操作不等于安全边界。
- 独立 Nginx 网关只公开 `/admin/`、`/mall/` 和 `/api/`；不要把 `/metrics` 或数据库端口暴露在公网。
