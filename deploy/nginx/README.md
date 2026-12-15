# Nginx 网关

`deploy/docker-compose.yml` 中的 `nginx` 服务是一个独立的 `nginx:1.27-alpine` 容器。Nginx 不打进 `admin` 或 `mall-web` 镜像，管理后台和用户商城都不作为常驻容器运行。运行时**只有这一个 nginx 容器**；`admin-build` 与 `mall-build` 只是一次性静态资源构建任务，不是第二个 nginx。

它统一提供三个路径：

1. `/admin/`：托管管理后台 SPA；
2. `/mall/`：托管用户商城前端 SPA；
3. `/api/`：通过 upstream `mall_api` 在 `app1` / `app2` 之间默认轮询，供管理后台、用户商城和真实客户端共同访问后端。

根路径 `/` 会 302 跳转到 `/mall/`。

## 部署链路

```text
admin 源码                                 mall-web 源码
  └─ admin-build（一次性 Node 20，base=/admin/）   └─ mall-build（一次性 Node 20，base=/mall/）
       └─ 写入命名卷 admin-dist                        └─ 写入命名卷 mall-dist
            └──────────────┬──────────────────────────────┘
                           ▼
                 nginx（独立容器，唯一常驻的 Nginx）
                   ├─ /admin/ → 管理后台 SPA（admin-dist）
                   ├─ /mall/  → 用户商城前端 SPA（mall-dist）
                   └─ /api/   → mall_api（app1 / app2 默认轮询）
```

- `admin-build`、`mall-build` 构建完成后退出，不需要常驻；
- `nginx` 等待两个构建任务都成功结束（`service_completed_successfully`）后才启动，并依赖 `app1` / `app2` 已启动；
- 修改任一前端源码后重新执行 `docker compose ... up -d --build`，会重新生成对应静态资源卷；
- 管理后台生产构建 base 为 `/admin/`，用户商城生产构建 base 为 `/mall/`，本地开发都使用根路径；
- 两个前端工程的静态文件都由同一个 Nginx 提供，API 同样统一走 `/api/`。

## 启动与升级

如果从旧版 Compose（`admin` 服务内置 Nginx）升级，先删除占用 8088 的旧 `mall-admin` 容器：

```powershell
docker rm -f mall-admin
```

完整启动：

```powershell
cd E:\wxworkspace\mall
docker compose -f deploy/docker-compose.yml up -d --build --remove-orphans
```

访问：

- 管理后台：<http://127.0.0.1:8088/admin/>（演示管理员 `admin / Admin@123456`）
- 用户商城：<http://127.0.0.1:8088/mall/>（在注册页创建买家账号，或使用已经注册的账号）
- 后端 API：<http://127.0.0.1:8088/api/v1/...>

查看构建/网关日志：

```powershell
docker compose -f deploy/docker-compose.yml logs --tail 100 admin-build mall-build
docker compose -f deploy/docker-compose.yml logs --tail 100 nginx
```

验证：

```powershell
docker compose -f deploy/docker-compose.yml ps -a
curl.exe -I http://127.0.0.1:8088/
curl.exe http://127.0.0.1:8088/admin/
curl.exe http://127.0.0.1:8088/mall/
curl.exe http://127.0.0.1:8088/api/v1/products
```

路径对应关系：`/admin/` 管理后台，`/mall/` 用户商城前端，`/api/` 后端。

如果只重建了 `app1` / `app2`，而网关突然返回 502，先确认后端健康，再让 Nginx 重新解析 upstream：

```powershell
docker exec mall-nginx nginx -s reload
```

## 替换 nginx.conf

网关配置在 [nginx.conf](nginx.conf)，Compose 将其只读挂载到：

```text
/etc/nginx/conf.d/default.conf
```

直接编辑宿主机文件即可，不需要重建镜像：

```powershell
# 1. 编辑 E:\wxworkspace\mall\deploy\nginx\nginx.conf

# 2. 校验配置
docker exec mall-nginx nginx -t

# 3. 热加载（不重启容器）
docker exec mall-nginx nginx -s reload

# 4. 查看日志确认
docker logs --tail 100 mall-nginx
```

使用 Compose 命令：

```powershell
docker compose -f deploy/docker-compose.yml exec nginx nginx -t
docker compose -f deploy/docker-compose.yml exec nginx nginx -s reload
```

如果编辑器采用“替换文件”的方式保存，导致单文件挂载没有及时刷新，可以只重建网关容器：

```powershell
docker compose -f deploy/docker-compose.yml up -d --force-recreate nginx
```

### 换成另一份配置文件

修改 `deploy/docker-compose.yml` 中 `nginx.volumes` 的宿主机源路径，例如：

```yaml
nginx:
  volumes:
    - ./nginx/custom-site.conf:/etc/nginx/conf.d/default.conf:ro
    - admin-dist:/usr/share/nginx/html/admin:ro
    - mall-dist:/usr/share/nginx/html/mall:ro
```

然后重建网关：

```powershell
docker compose -f deploy/docker-compose.yml up -d --force-recreate nginx
```

### 关于完整 nginx.conf

[nginx.conf](nginx.conf) 是 **http 级配置片段（upstream + server）**，不是完整主配置。如果使用包含 `events {}`、`http {}` 的完整 `nginx.conf`，需要把挂载目标改为：

```yaml
    - ./nginx/nginx.main.conf:/etc/nginx/nginx.conf:ro
```

同时自行处理以下事项，否则可能出现默认站点冲突或 404：

- 在主配置的 `http {}` 中加载站点配置；
- 静态文件目录仍是 `/usr/share/nginx/html`：管理后台在 `admin/`，用户商城在 `mall/`；
- API 反代、`/admin/` 与 `/mall/` 两条 SPA fallback 规则按你的主配置重建；
- 镜像默认的 `/etc/nginx/conf.d/default.conf` 是否还需要保留/覆盖。

不要把完整主配置直接挂到 `conf.d/default.conf`。

如果网关没有使用绑定挂载，而只是想临时替换配置，可以先 `docker cp` 再 reload：

```powershell
docker cp deploy\nginx\nginx.conf mall-nginx:/etc/nginx/conf.d/default.conf
docker exec mall-nginx nginx -t
docker exec mall-nginx nginx -s reload
```

`docker cp` 修改的是容器内文件，容器重建后会丢失；长期使用仍建议走 Compose 绑定挂载。

## 用户商城前端与客户端接入

- 管理后台、用户商城前端和后端统一通过这个 Nginx 访问，路径分别为 `/admin/`、`/mall/`、`/api/`；
- 用户商城源码在 [mall-web/](../../mall-web/README.md)，生产 base 设为 `/mall/`，由 `mall-build` 写入 `mall-dist` 卷后供 Nginx 只读挂载；
- 管理后台和用户商城前端都使用 history 路由；`/admin/`、`/mall/` 的未命中请求分别回退到各自的 `index.html`；
- 外部客户端访问 API 示例：`http://<gateway-host>:8088/api/v1/products`；
- 同一 Compose 网络内的客户端可以调用 `http://nginx/api/v1/...`，或直连 `app1:8080` / `app2:8080`；
- `/api/` 通过 upstream `mall_api` 在 `app1` / `app2` 之间默认轮询；Nginx 启动或 reload 时会解析这两个实例，重建其中一个实例后如遇 502，先确认后端健康再 reload；
- 同源托管后，管理后台和用户商城前端调用 `/api/` 不再跨域；外部客户端仍受后端 CORS 配置约束，当前为开发期允许所有来源，上线前应收紧为白名单；
- 生产环境建议只暴露网关端口，移除 `app1` / `app2` 的宿主机端口映射或通过防火墙限制。

## 相关文件

- [docker-compose.yml](../docker-compose.yml)：`admin-build`、`mall-build`、`nginx`、`admin-dist`、`mall-dist`；
- [nginx.conf](nginx.conf)：三路径路由、SPA fallback 与 API 代理；
- [mall-web/Dockerfile](../../mall-web/Dockerfile)：用户商城静态资源构建阶段；
- [mall-web/vite.config.ts](../../mall-web/vite.config.ts)：用户商城生产构建 base 为 `/mall/`；
- [mall-web/README.md](../../mall-web/README.md)：用户商城开发、页面与部署说明；
- [admin/Dockerfile](../../admin/Dockerfile)：管理后台静态资源构建阶段；
- [admin/vite.config.ts](../../admin/vite.config.ts)：管理后台生产构建 base 为 `/admin/`；
- [admin/README.md](../../admin/README.md)：管理后台开发与构建说明；
- [docs/ARCHITECTURE.md](../../docs/ARCHITECTURE.md)：部署架构说明。
