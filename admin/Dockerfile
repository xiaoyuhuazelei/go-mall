# syntax=docker/dockerfile:1

# 只负责构建管理后台静态资源。
# Nginx 不在这个镜像里；独立网关由 deploy/nginx 下的配置和 nginx 服务提供。
FROM node:20-alpine AS builder

WORKDIR /app

# 先安装依赖，利用镜像层缓存
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund

COPY . .
RUN npm run build

# 构建产物位于 /app/dist。
# Compose 的 admin-build 服务会把这里的 dist 复制到 admin-dist 共享卷后退出。
CMD ["sh", "-c", "echo 'admin image only builds /app/dist; use the Compose admin-build service.' >&2; exit 1"]
