# 监控栈（Prometheus + Grafana）

只服务 Docker Compose 全栈部署：

- Prometheus 同时抓取 `app1:8080/metrics`、`app2:8080/metrics`，并加载 `alerts.yml`；
- Grafana 通过 provisioning 自动配置数据源和 `Mall API Overview` 看板，不需要手工导入；
- 两个服务只绑定 `127.0.0.1`，不直接暴露到局域网/公网。

## 启动与访问

```powershell
# 全栈启动（会重建并启动 app1/app2 等全部服务）
docker compose -f deploy/docker-compose.yml up -d --build --remove-orphans

# 只启动 Prometheus + Grafana；Prometheus 依赖 app1/app2，Compose 会连带启动依赖
docker compose -f deploy/docker-compose.yml up -d prometheus grafana
```

| 服务 | 地址 | 默认凭据 |
| --- | --- | --- |
| Prometheus | <http://127.0.0.1:9090> | 无 |
| Grafana | <http://127.0.0.1:3000> | `admin` / `mall-grafana`（可用 `GRAFANA_ADMIN_PASSWORD` 覆盖） |

首次启动 Grafana 前可以改密码：

```powershell
$env:GRAFANA_ADMIN_PASSWORD = "换成你自己的密码"
docker compose -f deploy/docker-compose.yml up -d grafana
```

> `GF_SECURITY_ADMIN_PASSWORD` 只在 Grafana 首次创建管理员时生效；已有 `mall-grafana-data` 卷时，改宿主机环境变量不会自动改已有密码，需要在 Grafana UI 里修改。
>
> 生产部署请不要保留演示密码；如果 Grafana 需要跨机访问，请放在网关/内网反向代理后并限制来源。

## 文件

```text
deploy/monitoring/
├── prometheus/
│   ├── prometheus.yml          # 抓取目标、规则文件
│   └── alerts.yml              # 7 条基础告警规则
└── grafana/
    ├── provisioning/
    │   ├── datasources/prometheus.yml
    │   └── dashboards/dashboards.yml
    └── dashboards/mall-overview.json  # 看板 JSON
```

看板加载在 Grafana 的 **Mall** 文件夹，名称为 `Mall API Overview`。

## 看板内容

- 顶部概览：存活实例数、请求 QPS、5xx 比例、P95 延迟、在途请求；
- HTTP：按状态码的请求速率、按路由 Top 5 的 P95 延迟；
- 业务：下单结果（`success` / `out_of_stock` / `error`）、支付与取消、限流拒绝；
- 缓存与库存闸门：商品缓存命中率、闸门裁决、闸门 Redis 错误；
- 对账与 MQ：距最近对账成功时间、近 1 小时修正数、对账耗时 P95、MQ 消费 P95、MQ 消息速率。

指标口径见 [docs/ARCHITECTURE.md](../../docs/ARCHITECTURE.md) 的 10.2 节；PromQL 示例也在那里。

## 告警规则

`prometheus/alerts.yml` 当前包含：

| 告警 | 触发条件（简化） | 级别 |
| --- | --- | --- |
| `MallAPIInstanceDown` | 某个 `mall-api` 目标连续 2 分钟抓取失败 | critical |
| `MallHigh5xxRate` | 5xx 占比连续 2 分钟高于 5% | warning |
| `MallHighP95Latency` | 整体 P95 连续 5 分钟高于 1s | warning |
| `MallOrderCreationErrors` | 5 分钟内非库存原因下单错误 > 3 次 | warning |
| `MallStockGateRedisErrors` | 5 分钟内闸门 Redis 错误 > 3 次 | warning |
| `MallStockReconcileStale` | 对账超过 15 分钟没有成功 | warning |
| `MallMQErrors` | 5 分钟内 MQ 收发错误 > 0 | warning |

查看规则状态：

```powershell
curl.exe http://127.0.0.1:9090/rules
curl.exe http://127.0.0.1:9090/alerts
```

**当前没有接 Alertmanager**：规则会被 Prometheus 计算并在 `/alerts` 显示 pending/firing，但不会发送邮件、微信或 Webhook。需要通知渠道时，再增加 Alertmanager 服务，并在 `prometheus.yml` 里配置 `alerting.alertmanagers`。对账告警只在 `last_success_timestamp > 0` 时生效，避免服务刚启动、还没跑过对账就误报。

## 修改配置

- 抓取目标：编辑 `prometheus/prometheus.yml` 的 `scrape_configs`，重建/重启 `prometheus`；
- 告警规则：编辑 `prometheus/alerts.yml`，重启 `prometheus`，或调用 `POST /-/reload`（已启用 `--web.enable-lifecycle`）；
- 看板：编辑 `grafana/dashboards/mall-overview.json` 后重启 `grafana`；providers 每 30 秒检查一次文件，但 `allowUiUpdates` 为 `false`，不要只改 UI 不落文件；
- 数据卷：`mall-prometheus-data` 保留 15 天时序数据，`mall-grafana-data` 保存 Grafana 管理员与 UI 状态；`docker compose down -v` 会一并删除。

## 安全注意

- `/metrics` 本身不做鉴权；Compose 中 `app1:8080`、`app2:8081` 的端口仅用于本地验证，生产应移除宿主机端口，只让 Prometheus 通过 Compose 内网访问；
- Prometheus/Grafana 的宿主机端口已绑定 `127.0.0.1`，如果需要在其他机器查看，请通过 SSH 隧道或带鉴权的反向代理，不要直接改成 `0.0.0.0`。
