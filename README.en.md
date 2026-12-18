English | [简体中文](README.md)

# go-mall

[![CI](https://github.com/xiaoyuhuazelei/go-mall/actions/workflows/ci.yml/badge.svg)](https://github.com/xiaoyuhuazelei/go-mall/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

Go 1.26 + Gin + GORM e-commerce backend with multi-SKU products, cache stampede protection, SKU-level oversell prevention, RocketMQ delayed order cancellation, and Prometheus/Grafana monitoring.

> A complete backend project for portfolio and interview use: clear layering, explicit boundaries, and verifiable critical paths.
> 82 smoke assertions plus dedicated checks for SKU, coupons, payment callbacks, address book, and favorites, concurrency correctness tests, and automated timeout tests.
>
> Admin console: `admin/` (Vue 3 + TypeScript + Element Plus), covering login, dashboard, products, categories, orders, coupons, and user management.
>
> Storefront: `mall-web/` (Vue 3 + TypeScript + Vite + Pinia), covering the home page, category search, product details, cart, checkout, coupons, favorites, orders, sign-up/sign-in, and account pages with a custom cream-and-vermilion storefront visual design.

## Highlights

- **Layering**: `router → controller → service → repository → model`; `pkg/*` never depends on `internal/*`
- **Caching**: cache-aside for product details, singleflight request coalescing + distributed lock + logical-expiration background refresh + list versioning
- **Inventory**: SKU-level `stock / locked_stock / sales` tri-state inventory with conditional `UPDATE`, a Redis admission gate (fail-open), and SKU-level reconciliation
- **Products**: multi-SKU products with independent price, stock, and sales; legacy products are automatically backfilled with a default SKU; category tree up to three levels with cycle protection; parent-category filters automatically include descendants
- **Orders**: CAS state machine (pending payment → paid → shipped → completed / canceled), RocketMQ delayed cancellation with database-scan fallback, automatic scan-rate downgrade when MQ is unavailable
- **Address book**: create, read, update, and delete shipping addresses with transactional default-address switching; `address_id` at checkout creates an address snapshot, and deleting an address never changes historical orders
- **Coupons**: fixed-amount coupons with a claim center, one coupon per user per campaign, atomic inventory deduction, redemption at checkout, return on cancellation or timeout, and retained usage after payment; disabling a campaign only blocks new claims
- **Favorites**: authenticated users can favorite and unfavorite products; a `(user_id, product_id)` unique key guarantees idempotency under concurrency; paginated favorites read current product data, keep unavailable products, and filter soft-deleted products
- **Payment callback**: mock gateway callback with HMAC-SHA256 signature verification, timestamp replay protection, amount validation, and idempotent handling of repeated callbacks
- **Observability**: structured zap logs with `request_id`; 15 categories of custom Prometheus metrics (plus Go/process collectors); built-in Prometheus + Grafana in Compose with an auto-loaded dashboard and seven baseline alert rules
- **Protection**: Redis token-bucket rate limits for login by IP and order creation by user, with fail-open behavior when Redis is unavailable
- **Tests**: 82 smoke checks, dedicated SKU tests, 52 coupon checks, 17 payment callback checks, 24 address checks, favorite tests, oversell-prevention correctness tests, timeout tests, and a one-command database reset script
- **Admin console**: Vue 3 + TypeScript + Element Plus with admin-only APIs, immediately effective role changes, products/SKUs, categories, orders, coupons, users, and dashboard
- **Storefront**: Vue 3 + TypeScript + Vite + Pinia with a custom cream-and-vermilion visual style covering browsing, search, SKU selection, cart, checkout, coupons, orders, shipping addresses, and account flows
- **Deployment**: standalone `nginx` gateway container serving `/admin/` (admin console), `/mall/` (storefront), and `/api/` (backend); Prometheus/Grafana monitoring starts with the full Compose stack

> Multi-SKU products are wired through the full stack: the admin console edits SKUs in a table, the storefront supports SKU selection on product pages, and cart/order snapshots retain SKU data. The legacy `product_id` add-to-cart endpoint remains available for compatibility.

## Tech Stack

| Category | Choice |
| --- | --- |
| Language / Framework | Go 1.26 / Gin v1.10 |
| ORM | GORM v1.25 + MySQL driver |
| Configuration | viper (YAML + environment-variable overrides, validated at startup) |
| Logging | zap + lumberjack (JSON, leveled, size-based rotation) |
| Authentication | JWT HS256 (golang-jwt/v5) |
| Password Hashing | bcrypt |
| Cache | Redis 7 + go-redis (product-detail cache-aside, singleflight + distributed lock) |
| Admin Console | Vue 3 + TypeScript + Vite + Element Plus + Pinia (`admin/`) |
| Storefront | Vue 3 + TypeScript + Vite + Pinia + Vue Router + Axios (`mall-web/`) |
| Gateway | Nginx 1.27 in a standalone container serving `/admin/`, `/mall/`, and `/api/` |
| Monitoring | Prometheus v2.54 + Grafana 11.2 (Compose services with provisioned data source, dashboard, and alert rules) |

## Project Layout

```text
cmd/api              Entry point: dependency wiring, startup, graceful shutdown
config               viper configuration loading and validation
internal/model       GORM entities
internal/dto         Request/response DTOs and validation
internal/repository  Data access (interfaces + GORM implementations)
internal/service     Business logic, transactions, domain errors
internal/controller  HTTP binding and response helpers
internal/middleware  Middleware (request_id / access log / recovery / CORS / JWT / rate limit / admin check / callback signature)
internal/router      Route registration and controller injection
pkg                  logger / errs / response / database / cache / mq / stock / idem / ratelimit / pay / metrics / ctxdata / utils
deploy               Docker Compose, initialization SQL, RocketMQ config, Nginx gateway, and monitoring (Prometheus/Grafana) config
scripts              API smoke tests (TypeScript + ts-node)
admin                Vue 3 admin console (separate npm project; Docker build output is served by the Nginx gateway)
mall-web             Vue 3 storefront (separate npm project; Docker build output is served by the same Nginx gateway)
```

## Layering Rules

```text
router → controller → service → repository → model
```

- Controllers never import `gorm`; services never import `gin`
- Repositories return lower-level errors; services translate them into business errors
- `pkg/*` never imports `internal/*`
- Transactions go through `database.Tx(ctx, db, fn)`; repositories use `database.From(ctx, db)` to join the active transaction automatically

## Requirements

| Dependency | Version | Notes |
| --- | --- | --- |
| Go | 1.26+ | Build and run (`go.mod` and Docker builds both use 1.26) |
| MySQL | 8.0 | Docker is recommended |
| Redis | 7.x | Product-detail cache; falls back to cacheless mode when unavailable |
| RocketMQ | 4.9.7 | Delayed order-timeout messages; falls back to database scanning when unavailable |
| Node | 14+ | Test scripts only; scripts remain compatible with Node 14 |
| Prometheus / Grafana | v2.54.1 / 11.2.0 | Monitoring stack for the full Docker Compose setup; not part of Go/frontend builds |
| Node (admin / storefront) | 18.18+ | Development/build for `admin/` and `mall-web/`; Docker builds use Node 20 |

> On Windows PowerShell, running `npm` directly may resolve `npm.ps1` and be blocked by the default execution policy. Do not change the policy: use `npm.cmd`, or use the bundled `admin/start-dev.cmd` and `mall-web/start-dev.cmd` scripts, which invoke `npm.cmd` explicitly.

## Quick Start

### Option 1: Run the API locally (Windows PowerShell)

```powershell
# 1. Start only the infrastructure; avoid starting app1/app2/nginx, which bind ports 8080/8081
docker compose -f deploy/docker-compose.yml up -d mysql redis namesrv broker

# 2. Prepare the configuration
Copy-Item config/config.example.yaml config/config.yaml

# 3. Download dependencies and run
go mod tidy
go run ./cmd/api -config config/config.yaml
```

> On **first** container startup (empty data volume), MySQL automatically executes `deploy/sql`; it does not rerun when the volume already exists.
> Use `scripts/db-init.ts` to import manually (idempotent and repeatable). Existing data volumes on staging or temporary environments can use `--no-seed` to skip demo data and the admin seed imported by the script. Note: on an empty volume, the MySQL entrypoint imports every SQL file in the mounted directory, and `--no-seed` cannot change that. Production should use a migration-only deployment and a versioned migration tool with rollback support. Do not use this local demo Compose stack in production.
>
> First RocketMQ dependency pull: `go get github.com/apache/rocketmq-client-go/v2@v2.1.2 && go mod tidy`.
> If RocketMQ is not running locally, set `mq.enabled` to `false` in `config.yaml`; order timeout handling falls back to database scanning (the startup log emits a WARN, and functionality is unaffected).

### Option 2: Start the full stack with Docker (MySQL + Redis + two API instances + Nginx gateway + monitoring)

> When upgrading from an older Compose setup where the `admin` service bundled Nginx, first run `docker rm -f mall-admin` to release port 8088; this is unnecessary in a new environment.

```powershell
docker compose -f deploy/docker-compose.yml up -d --build --remove-orphans
curl.exe http://127.0.0.1:8080/healthz   # app1 liveness
curl.exe http://127.0.0.1:8080/readyz    # app1 readiness (pings MySQL)
curl.exe http://127.0.0.1:8081/readyz    # app2 readiness (pings MySQL)
# Admin console: http://127.0.0.1:8088/admin/ (demo account admin / Admin@123456)
# Storefront:     http://127.0.0.1:8088/mall/
# Backend API:    http://127.0.0.1:8088/api/v1/...
# Prometheus:     http://127.0.0.1:9090
# Grafana:        http://127.0.0.1:3000 (default admin / mall-grafana; override with GRAFANA_ADMIN_PASSWORD)
```

- Multi-stage build: `golang:1.26-alpine` compiles, `alpine` runs; the image is small.
- **This Compose file is a local demo orchestration, not a production template**: `MALL_APP_ENV=dev`, every host port is bound to `127.0.0.1`, and the demo admin `admin / Admin@123456` is imported automatically. Never expose it directly to a LAN or the public internet.
- **The two API instances share one MySQL and one Redis**, demonstrating that singleflight is process-local while cross-instance coordination relies on a Redis distributed lock.
- Container configuration is supplied entirely through environment variables (`MALL_MYSQL_HOST=mysql`, `MALL_REDIS_HOST=redis`, `MALL_SERVER_TRUSTED_PROXIES=172.16.0.0/12`, etc.); no configuration file is mounted.
- The RocketMQ broker runs as `user: root`: the named volume `/home/rocketmq/store` is initially owned by root, so the image default user fails to start due to lack of write permission (exit code 253 with empty `docker logs`; actual logs are in `/home/rocketmq/logs/rocketmqlogs/broker.log`).
- `nginx` is the only runtime Nginx gateway container. It serves `/admin/` (admin console), `/mall/` (storefront), and `/api/` (backend), with the `mall_api` upstream round-robin between `app1` and `app2` by default; `/` redirects to `/mall/`.
- `admin-build` is a one-shot Node 20 build job that writes the production `admin/dist` (base `/admin/`) into the shared `admin-dist` volume and exits; `admin` is no longer a long-running container.
- `mall-build` is another one-shot Node 20 build job that writes the production `mall-web/dist` (base `/mall/`) into the shared `mall-dist` volume and exits; Nginx mounts both `admin-dist` and `mall-dist` read-only.
- The storefront covers home, category search, product details, cart, checkout, coupons, favorites, orders, sign-up/sign-in, and account pages. It only uses existing backend APIs; see [mall-web/README.md](mall-web/README.md).
- Run `nginx -t` and `nginx -s reload` after changing `deploy/nginx/nginx.conf`. On first database initialization, `008_admin_seed.sql` creates the demo admin. **Delete the seed file or change the password immediately on first login before production deployment.**
- Compose sets `MALL_MQ_ENABLED=false` by default; order timeouts fall back to database scanning. To exercise RocketMQ delayed messages, update `brokerIP1` in `deploy/rocketmq/broker.conf`, set `MALL_MQ_ENABLED=true`, and restart the related containers. The default demo does not depend on MQ and remains functional.
- Monitoring stack: `prometheus` scrapes `/metrics` on `app1`/`app2`, and `grafana` loads its data source and dashboard through provisioning. Both bind only to `127.0.0.1`. Alert rules live in `deploy/monitoring/prometheus/alerts.yml`; see [deploy/monitoring/README.md](deploy/monitoring/README.md).
- Compose uses demo MySQL credentials, JWT secrets, a payment callback secret, and the mock payment endpoint. Production requires an independent configuration: replace every default secret, disable `payment.mock_pay_enabled` and the frontend `VITE_MOCK_PAY_ENABLED`, remove demo seeds, avoid publishing database/Redis/RocketMQ/app ports, and add TLS in front of the gateway. The current mock payment implementation has no payment ledger, refunds, or reconciliation.
- `scripts/db-init.ts` is an idempotent initialization script for local/staging use with no migration version or rollback tracking. Production should use a versioned migration workflow such as goose, golang-migrate, or Atlas.

Stop the stack:

```bash
docker compose -f deploy/docker-compose.yml down      # keep data volumes
docker compose -f deploy/docker-compose.yml down -v   # remove data as well
```

### Option 3: Run the admin console locally

Start the backend using Option 1 first (or start only MySQL/Redis and run the API with `go run`), then start the frontend:

```powershell
cd admin
npm.cmd install
npm.cmd run dev
```

Open <http://localhost:5173>. Vite proxies `/api` to `http://127.0.0.1:8080`. The local development server uses the root path; the Docker production build uses `/admin/`.

If Windows uses nvm and the default version is still Node 14, run the bundled script to use Node 22.10.0 only for the current process without changing the global nvm default:

```powershell
cd admin
.\start-dev.cmd              # npm run dev
.\start-dev.cmd typecheck    # vue-tsc
.\start-dev.cmd build        # typecheck + build
```

See [admin/README.md](admin/README.md) for script details and environment-variable overrides.

For an existing database, import the admin seed first (Docker runs it automatically on first volume initialization):

```powershell
Get-Content deploy/sql/008_admin_seed.sql -Raw |
  docker exec -i mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456
```

### Option 4: Run the storefront locally

Start the backend using Option 1 first, then start the storefront in another terminal:

```powershell
cd mall-web
npm.cmd install
npm.cmd run dev
```

Open <http://localhost:5174/>. Vite proxies `/api` to `http://127.0.0.1:8080`. There is no demo buyer account; create one on the registration page. For a local production preview, run `npm.cmd run preview` (<http://localhost:4174/mall/>).

If Windows uses nvm and the default is still Node 14, `mall-web` provides the same per-process Node 22.10.0 script:

```powershell
cd mall-web
.\start-dev.cmd              # npm run dev
.\start-dev.cmd typecheck    # vue-tsc
.\start-dev.cmd build        # typecheck + build
.\start-dev.cmd preview      # preview dist/
```

For detailed pages, APIs, and deployment notes, see [admin/README.md](admin/README.md), [mall-web/README.md](mall-web/README.md), and the Nginx gateway/client integration guide in [deploy/nginx/README.md](deploy/nginx/README.md).

## Command Reference (Windows PowerShell)

### 1. Local startup (MySQL container + Go process)

```powershell
# Run from the repository root
Copy-Item config/config.example.yaml config/config.yaml -Force
docker compose -f deploy/docker-compose.yml up -d mysql redis
go mod tidy
go run ./cmd/api -config config/config.yaml
```

### 2. Build and static checks

```powershell
# Run from the repository root
go build ./...
go vet ./...
gofmt -l .
```

Admin console and storefront (requires Node 18.18+):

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

The per-process Node 22.10.0 scripts are also available: `cd admin; .\start-dev.cmd build` and `cd mall-web; .\start-dev.cmd build`.

### 3. Full Docker stack (MySQL + Redis + app1/app2 + Nginx gateway + monitoring)

```powershell
# Run from the repository root
docker compose -f deploy/docker-compose.yml up -d --build --remove-orphans
docker compose -f deploy/docker-compose.yml logs -f app1
docker compose -f deploy/docker-compose.yml logs --tail 100 admin-build mall-build
# Admin console: http://127.0.0.1:8088/admin/
# Storefront: http://127.0.0.1:8088/mall/ ; API: http://127.0.0.1:8088/api/v1/...
# Prometheus: http://127.0.0.1:9090 ; Grafana: http://127.0.0.1:3000 (admin / mall-grafana)
docker compose -f deploy/docker-compose.yml down
```

### 4. Tests (schema → smoke → concurrency correctness)

```powershell
cd scripts
npm install
npx ts-node --transpile-only db-init.ts
npx ts-node --transpile-only smoke.ts
npx ts-node --transpile-only sku-test.ts
npx ts-node --transpile-only coupon-test.ts
npx ts-node --transpile-only load.ts --concurrency 20 --stock 5
```

### 5. Database troubleshooting

```powershell
chcp 65001   # Windows consoles default to GBK; switch to UTF-8 to avoid garbled Chinese output
docker exec -it mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456 -e "SHOW TABLES FROM mall;"
docker exec -it mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456 -e "SELECT id,username,status FROM mall.users;"
docker compose -f deploy/docker-compose.yml logs -f mysql
```

### 6. Cache verification

```powershell
# Run from the repository root
# First request: MISS (load from MySQL and populate cache); second request: HIT
curl.exe -i http://127.0.0.1:8080/api/v1/products/1 | Select-String "X-Cache"
curl.exe -i http://127.0.0.1:8080/api/v1/products/1 | Select-String "X-Cache"

# Both instances share cache: reading the same product from app2 should also be HIT
curl.exe -i http://127.0.0.1:8081/api/v1/products/1 | Select-String "X-Cache"

# Inspect Redis keys and TTL directly (avoid KEYS in production; use --scan)
docker exec -it mall-redis redis-cli --scan --pattern "mall:product:*"
docker exec -it mall-redis redis-cli TTL "mall:product:detail:1"

# Circuit-breaker check: stop Redis; the first few requests are slow, then reads go straight to MySQL
docker stop mall-redis
Measure-Command { curl.exe -s -o NUL http://127.0.0.1:8080/api/v1/products/1 }
docker start mall-redis
```

### 7. Logical-expiration verification

Set the logical TTL to two seconds (restart the service after changing it):

```powershell
$env:MALL_REDIS_PRODUCT_TTL = "2s"
go run ./cmd/api -config config/config.yaml
```

In another terminal, observe the state changes:

```powershell
curl.exe -i http://127.0.0.1:8080/api/v1/products/1 | Select-String "X-Cache"   # MISS
Start-Sleep -Seconds 3
curl.exe -i http://127.0.0.1:8080/api/v1/products/1 | Select-String "X-Cache"   # STALE (old value + background refresh)
curl.exe -i http://127.0.0.1:8080/api/v1/products/1 | Select-String "X-Cache"   # HIT
```

> After logical expiration, the key remains for `redis.stale_retention` (5 minutes by default). **STALE is visible only inside that window.** Once the physical retention window passes and the key is evicted, reads become MISS.
>
> The list cache has no logical expiration and only reports HIT/MISS:

```powershell
curl.exe -i "http://127.0.0.1:8080/api/v1/products?page=1&size=10" | Select-String "X-Cache"   # MISS
curl.exe -i "http://127.0.0.1:8080/api/v1/products?page=1&size=10" | Select-String "X-Cache"   # HIT
# Changing any product increments mall:ver:product:list, invalidating old list keys
curl.exe -i "http://127.0.0.1:8080/api/v1/products?page=1&size=10" | Select-String "X-Cache"   # MISS again
```

### 8. Order-timeout verification (RocketMQ delayed messages + database-scan fallback)

Run the script first. It creates an account, places an order, waits for timeout, and verifies stock and sales (about 2.5 minutes):

```powershell
cd scripts
npx ts-node --transpile-only mq-test.ts        # or npm run mq-test
```

For a manual check, set the order timeout to one minute in `config/config.yaml` (the minimum RocketMQ delay level is 1m) and restart the service:

```yaml
order:
  timeout: 1m
  scan_interval: 5s
```

The startup log should contain:

```json
{"msg":"订单超时扫描已启动","timeout":"1m0s","interval":"5s","degraded_interval":"10s","mq_healthy":true}
{"msg":"RocketMQ 消费者已启动","group":"mall-order-timeout"}
```

After placing an order without paying, wait about one minute and check:

```powershell
# Redis and MySQL stock are restored, locked_stock returns to zero, and the order status becomes 2
docker exec mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456 -e `
  "SELECT id,stock,locked_stock,sales FROM mall.products WHERE id=<id>;"
docker exec mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456 -e `
  "SELECT id,order_no,status FROM mall.orders ORDER BY id DESC LIMIT 3;"
```

Fallback check: set `mq.enabled` to `false` and restart. The log emits a WARN, the scan interval switches to `scan_interval_degraded`, and timeout cancellation still works. This demonstrates that an unavailable MQ does not block order creation.

### 9. Inventory-consistency troubleshooting

If cancelling an order produces either of these logs:

| Log message | Meaning | Action |
| --- | --- | --- |
| `SKU 不存在，跳过释放锁定库存` | The SKU referenced by the order item is gone (usually migration or manual cleanup) | No action required; the order is still canceled |
| `释放锁定库存失败：locked_stock 不足` | Inventory data is inconsistent (usually caused by manual stock changes) | Inspect and repair the data |

Inspect an SKU and its aggregated product inventory:

```sql
SELECT id, stock, locked_stock, sales, status, deleted_at FROM mall.products WHERE id = <id>;
SELECT id, product_id, stock, locked_stock, sales, status FROM mall.product_skus WHERE product_id = <id>;

SELECT o.id, o.status, oi.product_id, oi.sku_id, oi.quantity
  FROM mall.orders o
  JOIN mall.order_items oi ON oi.order_id = o.id
 WHERE o.status = 0 AND oi.product_id = <id>;
```

Under normal conditions, a SKU's `locked_stock` equals the sum of quantities in pending-payment orders for that SKU. The product row's `stock`, `locked_stock`, and `sales` are the sums of its enabled SKU rows for stock, all SKU locks, and all SKU sales respectively.

```powershell
docker exec mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456 -e `
  "SELECT stock, locked_stock, sales FROM mall.products WHERE id = <id>;"
```

> Known historical issue: an earlier version of `load.ts` used the seller token to cancel a buyer order (resulting in 404) and then deleted the product, leaving pending-payment orders attached to deleted products. The script now uses the buyer token and does not delete the product when cancellation fails; the server no longer gets stuck on this case.

### 10. Reset (database + Redis + RocketMQ)

This action is irreversible. By default it only prints the plan and requires `--yes`:

```powershell
cd scripts
npx ts-node --transpile-only reset.ts          # print the plan only
npx ts-node --transpile-only reset.ts --yes    # execute
```

It truncates all 11 tables (`order_items`, `orders`, `cart_items`, `user_coupons`, `coupons`, `user_addresses`, `user_favorites`, `product_skus`, `products`, `categories`, `users`), clears all `mall:*` cache and stock keys, and recreates RocketMQ topics, retry topics, and consumer groups. `--keep-users` retains users; `--skip-redis` and `--skip-mq` skip those components. See section 9 of [scripts/README.md](scripts/README.md).

### 11. Metrics and monitoring (Prometheus + Grafana)

When `metrics.enabled: true`, `/metrics` is exposed without authentication; keep it on an internal network only:

```powershell
curl http://127.0.0.1:8080/metrics | Select-String "mall_"
```

After running `smoke.ts`, `mall_http_requests_total`, `mall_cache_requests_total`, and `mall_orders_created_total` should have data. See section 10.2 of [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the metric list and PromQL examples.

After starting the full Compose stack:

```powershell
# Prometheus scrapes app1/app2 and loads deploy/monitoring/prometheus/alerts.yml
# Prometheus: http://127.0.0.1:9090
# Grafana: http://127.0.0.1:3000 (admin / mall-grafana)
# Dashboard: Mall → Mall API Overview
curl.exe http://127.0.0.1:9090/alerts
```

See [deploy/monitoring/README.md](deploy/monitoring/README.md) for monitoring files, alert rules, modification instructions, and the current limitation that Alertmanager is not connected.

## API

`Access` values: `Public`, `User` (signed-in user), `Admin`, `Signature` (payment callback), or `-`.

| Method | Path | Access | Description |
| --- | --- | --- | --- |
| POST | `/api/v1/users` | Public | Register (IP rate-limited; always creates a regular user) |
| POST | `/api/v1/auth/login` | Public | Login and return a JWT |
| GET | `/api/v1/profile` | User | Current signed-in user |
| GET | `/api/v1/users` | Admin | Paginated user list |
| GET | `/api/v1/users/:id` | Admin | User details |
| PATCH | `/api/v1/users/:id/status` | Admin | Enable/disable a user (current account cannot be disabled) |
| PATCH | `/api/v1/users/:id/role` | Admin | Grant/revoke the admin role (current account cannot be demoted) |
| GET | `/api/v1/categories` | Public | Flat category list including `parent_id` |
| GET | `/api/v1/categories/tree` | Public | Nested category tree (`children`) |
| POST | `/api/v1/admin/categories` | Admin | Create a category (supports `parent_id`, maximum three levels) |
| PUT | `/api/v1/admin/categories/:id` | Admin | Update a category (can move `parent_id`; cycle-protected) |
| DELETE | `/api/v1/admin/categories/:id` | Admin | Delete a category (rejected if it has children or products) |
| POST | `/api/v1/admin/products` | Admin | Create a product (off-shelf by default); accepts `skus` and generates a default SKU from `price`/`stock` when omitted; product `price`/`stock` are aggregate values |
| GET | `/api/v1/products` | Public | On-shelf products (`category_id` includes descendants; supports `keyword`/`min_price`/`max_price`/`sort`; prices/stocks are aggregates) |
| GET | `/api/v1/products/:id` | Public | Product details (enabled SKUs and `default_sku_id`) |
| GET | `/api/v1/admin/products` | Admin | All products including off-shelf items, with all SKUs for editing; supports keyword/category/status/price filters |
| PUT | `/api/v1/admin/products/:id` | Admin | Update a product; `skus` is the complete list (existing rows with `id` are updated, `status` enables/disables); legacy `price`/`stock` only support single-SKU compatibility |
| PATCH | `/api/v1/admin/products/:id/status` | Admin | Put on/off shelf (cannot go on-shelf with zero aggregate stock) |
| DELETE | `/api/v1/admin/products/:id` | Admin | Soft-delete a product (SKU rows are retained) |
| POST | `/api/v1/cart/items` | User | Add to cart (prefers `sku_id`, supports legacy `product_id`; existing items accumulate quantity) |
| GET | `/api/v1/cart` | User | Cart with live SKU prices, stock, and specs |
| PUT | `/api/v1/cart/items/:id` | User | Update quantity (1–99) |
| DELETE | `/api/v1/cart/items/:id` | User | Remove a cart item |
| DELETE | `/api/v1/cart` | User | Clear the cart |
| GET | `/api/v1/addresses` | User | Shipping addresses (default first) |
| POST | `/api/v1/addresses` | User | Add an address (first address becomes default; maximum of 20) |
| PUT | `/api/v1/addresses/:id` | User | Edit an address |
| DELETE | `/api/v1/addresses/:id` | User | Delete an address (deleting the default promotes another address automatically) |
| PATCH | `/api/v1/addresses/:id/default` | User | Set the default address (transactional switch) |
| GET | `/api/v1/coupons` | User | Claimable coupons (expired/disabled excluded, includes `claimed`; not-yet-started coupons are shown) |
| POST | `/api/v1/coupons/:id/claim` | User | Claim a coupon (one per user per coupon; atomic limited-inventory deduction) |
| GET | `/api/v1/coupons/mine` | User | My coupons (`available` / `used` / `expired`) |
| GET | `/api/v1/favorites` | User | Paginated favorites with current product data; soft-deleted products filtered out |
| POST | `/api/v1/favorites` | User | Favorite a product (idempotent) |
| GET | `/api/v1/favorites/:product_id/status` | User | Check whether the current user has favorited the product |
| DELETE | `/api/v1/favorites/:product_id` | User | Remove a favorite (idempotent) |
| POST | `/api/v1/orders` | User | Create an order from cart items (locks SKU inventory inside the transaction); supports `address_id` snapshots, `user_coupon_id` redemption, and `Idempotency-Key` deduplication |
| GET | `/api/v1/orders` | User | Paginated order list for the current user |
| GET | `/api/v1/orders/:id` | User | Order details (SKU code/spec/price snapshots) |
| POST | `/api/v1/orders/:id/cancel` | User | Cancel an order, release locked inventory, and return redeemed coupons |
| POST | `/api/v1/orders/:id/confirm` | User | Confirm receipt (shipped → completed; only for own orders) |
| POST | `/api/v1/orders/:id/pay` | User | Mock payment (pending → paid; converts locked inventory to sales); registered only when `payment.mock_pay_enabled=true`, must be disabled in production |
| POST | `/api/v1/payments/callback` | Signature | Mock payment gateway callback (HMAC signature, timestamp, amount validation; repeated callbacks are idempotent) |
| GET | `/api/v1/admin/dashboard` | Admin | Dashboard overview and recent orders |
| GET | `/api/v1/admin/orders` | Admin | All orders, paginated, filtered by order number, receiver, phone, or status |
| GET | `/api/v1/admin/orders/:id` | Admin | Order details from the admin view |
| POST | `/api/v1/admin/orders/:id/ship` | Admin | Ship an order (paid → shipped; repeated shipping returns 409) |
| GET | `/api/v1/admin/coupons` | Admin | Paginated coupons with keyword and enabled/disabled filters |
| POST | `/api/v1/admin/coupons` | Admin | Create a fixed-amount coupon (value, threshold, stock, claim window) |
| PATCH | `/api/v1/admin/coupons/:id/status` | Admin | Enable/disable a coupon (disabling only blocks new claims; already claimed coupons remain usable) |
| GET | `/healthz` | Public | Liveness check (does not check dependencies) |
| GET | `/readyz` | Public | Readiness check (pings MySQL; returns 503 when a dependency is unavailable) |
| GET | `/metrics` | Public | Prometheus metrics (when `metrics.enabled` is on) |

Authentication uses `Authorization: Bearer <token>`. Payment callbacks instead use `X-Pay-Timestamp` + `X-Pay-Signature`.

> The Compose gateway entry point is `http://127.0.0.1:8088/api/v1/...`, and host ports bind to loopback only. The admin console, storefront, and clients share this entry point, and the gateway round-robins between `app1` and `app2` by default. For cross-machine access, explicitly adjust ports and add TLS and access control at the deployment layer; never expose the demo configuration directly.

**Admin users**: registration always creates a regular user (`role=0`) and provides no self-service privilege escalation. The first admin must be granted by an operator through the database or a seed script. Admin endpoints check the role and status from the database on every request, so demotion or disabling takes effect immediately. Protected user endpoints also verify account status from the database, so a disabled user's old token cannot place orders.

For local demos, `deploy/sql/008_admin_seed.sql` creates `admin / Admin@123456` (**delete the seed or change the password immediately in production**). To import it into an existing database:

```powershell
Get-Content deploy/sql/008_admin_seed.sql -Raw |
  docker exec -i mall-mysql mysql --default-character-set=utf8mb4 -uroot -p123456
```

Alternatively, promote an existing registered user manually:

```powershell
docker exec mall-mysql mysql -uroot -p123456 mall -e "UPDATE users SET role=1 WHERE username='alice';"
```

Both `GET /api/v1/products/:id` and `GET /api/v1/products` return `X-Cache: HIT|MISS|STALE` headers for cache observation (`STALE` means the value was logically expired; the old value was returned while a background refresh was started; the list cache has no logical expiration and reports only HIT/MISS).

```powershell
# Register
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/api/v1/users `
  -ContentType 'application/json' `
  -Body '{"username":"alice","password":"123456","nickname":"Alice"}'

# Log in and save the token
$login = Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/api/v1/auth/login `
  -ContentType 'application/json' `
  -Body '{"username":"alice","password":"123456"}'
$token = $login.data.token

# Access a protected endpoint
Invoke-RestMethod -Uri http://127.0.0.1:8080/api/v1/profile `
  -Headers @{ Authorization = "Bearer $token" }
```

## Response Envelope and Error Codes

```json
{
  "code": 0,
  "message": "ok",
  "data": {},
  "request_id": "3f93d7d98cb5b6250b4873f7c2368492"
}
```

| Range | Codes | Description |
| --- | --- | --- |
| 1xxxx | 10000–10006 | General: internal error, invalid parameter, 404, 401, 403, rate limit, dependency unavailable (503) |
| 2xxxx | 20001–20005 | User: not found, already exists, wrong password, invalid token, disabled account |
| 3xxxx | 30001–30012 | Categories, products, and SKUs: not found, duplicate name/code/spec, children/products exist, invalid price, invalid stock, category depth limit, SKU off-shelf |
| 4xxxx | 40001–40014 | Cart, orders, addresses, and coupons: missing item, invalid quantity, missing order, insufficient stock, off-shelf, invalid state, empty cart, request in flight, missing address, coupon unavailable/sold out/already claimed/threshold not met |
| 5xxxx | 50001–50002 | Payment callback: invalid signature (401), amount mismatch with order (400) |

## Tests

Unit tests (miniredis, no containers required):

```powershell
go test ./... -race
```

End-to-end scripts (require MySQL / Redis / RocketMQ and the API to be running):

```powershell
cd scripts
npm install                                    # first run only
npx ts-node --transpile-only db-init.ts        # create schema (idempotent; use --no-seed for staging)
npx ts-node --transpile-only smoke.ts          # 82 end-to-end assertions including cache and invalidation
npx ts-node --transpile-only coupon-test.ts    # coupons: concurrent claims, checkout redemption, cancellation refunds, disabling, idempotency (52 checks)
npx ts-node --transpile-only load.ts --concurrency 20 --stock 5   # concurrency oversell prevention
npx ts-node --transpile-only idem-test.ts                        # idempotency key: concurrent requests with the same key create one order
npx ts-node --transpile-only ratelimit-test.ts                   # rate limiting: returns 429 after burst
npx ts-node --transpile-only pay-test.ts                         # payment callbacks: signature, amount, idempotent repeats (17 checks)
npx ts-node --transpile-only address-test.ts                     # addresses: CRUD, default switching, authorization, snapshots (24 checks)
```

See [scripts/README.md](scripts/README.md) for details.

The GitHub Actions pipeline (`.github/workflows/ci.yml`) has four jobs:

- Go: `gofmt`, `go vet`, `go build`, `go test -race`;
- Frontend matrix: `admin` and `mall-web` each run `npm ci`, `npm run typecheck`, and `npm run build` (Node 20);
- Test scripts: `scripts` runs `npm ci` and `npm run typecheck`;
- Compose: `docker compose -f deploy/docker-compose.yml config --quiet` validates the composition, and `jq empty` validates the Grafana dashboard JSON.

End-to-end scripts that depend on MySQL/Redis/RocketMQ are not run in CI; run them locally as described in this README or in [scripts/README.md](scripts/README.md).

## Configuration Overrides

Environment variables take precedence over YAML. The prefix is `MALL_`, and hierarchy levels use underscores:

```powershell
$env:MALL_MYSQL_PASSWORD = "xxxx"
go run ./cmd/api -config config/config.yaml
```

Trusted proxies (controls whether `c.ClientIP()` accepts `X-Forwarded-For`; list only gateway addresses/CIDRs):

```powershell
$env:MALL_SERVER_TRUSTED_PROXIES = "127.0.0.1,::1"
```

Cache circuit-breaker overrides, for example a shorter 10-second cooldown:

```powershell
$env:MALL_REDIS_BREAKER_COOLDOWN = "10s"
$env:MALL_REDIS_BREAKER_THRESHOLD = "5"
```

Order timeout overrides (shorten to one minute for demos):

```powershell
$env:MALL_ORDER_TIMEOUT = "1m"
$env:MALL_ORDER_SCAN_INTERVAL = "5s"
$env:MALL_ORDER_SCAN_BATCH = "100"
```

RocketMQ settings:

```powershell
$env:MALL_MQ_ENABLED = "true"
$env:MALL_MQ_NAME_SERVER = "127.0.0.1:9876"
$env:MALL_MQ_LOG_LEVEL = "warn"   # RocketMQ SDK logging; use debug when investigating consumers
```

Inventory admission gate and reconciliation:

```powershell
$env:MALL_STOCK_ENABLED = "true"          # false falls back to MySQL conditional updates only
$env:MALL_STOCK_RESERVE_TTL = "40m"       # 0 means order.timeout + 10m
$env:MALL_STOCK_RECONCILE_INTERVAL = "1m" # reconciliation interval (cursor pagination)
$env:MALL_STOCK_RECONCILE_BATCH = "500"   # products processed per round
```

Prometheus metrics:

```powershell
$env:MALL_METRICS_ENABLED = "true"
$env:MALL_METRICS_PATH = "/metrics"
```

Rate limits (login/register by IP; order creation by user):

```powershell
$env:MALL_RATELIMIT_LOGIN_BURST = "10"
$env:MALL_RATELIMIT_REGISTER_BURST = "20"
$env:MALL_RATELIMIT_ORDER_BURST = "50"
```

Payment (mock gateway):

```powershell
$env:MALL_PAYMENT_CALLBACK_SECRET = "your-secret"
$env:MALL_PAYMENT_MAX_SKEW = "5m"
# The mock payment endpoint is for local demos only; production startup validation rejects mock_pay_enabled=true
$env:MALL_PAYMENT_MOCK_PAY_ENABLED = "true"
$env:MALL_PAYMENT_ENABLED = "true"
```

## Documentation

The detailed documents linked below are currently written in Chinese.

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): **architecture and implementation internals (maintained alongside feature changes)**
- [admin/README.md](admin/README.md): admin console pages, admin seed, APIs, and deployment
- [mall-web/README.md](mall-web/README.md): storefront pages, APIs, local development, and deployment
- [deploy/nginx/README.md](deploy/nginx/README.md): Nginx gateway paths, configuration replacement, and storefront/client integration
- [deploy/monitoring/README.md](deploy/monitoring/README.md): Prometheus + Grafana stack, dashboards, and alert rules
- [scripts/README.md](scripts/README.md): test script usage (schema initialization, smoke tests, concurrency, timeout verification)
- [docs/interview.md](docs/interview.md): design and interview presentation notes
- [docs/DEPENDENCIES.md](docs/DEPENDENCIES.md): dependency list and purposes
