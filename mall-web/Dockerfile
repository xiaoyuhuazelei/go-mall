# syntax=docker/dockerfile:1

# 只负责构建用户商城静态资源。
# Nginx 不在这个镜像里；独立网关由 deploy/nginx 下的配置和 nginx 服务提供。
FROM node:20-alpine AS builder

ARG VITE_MOCK_PAY_ENABLED=false
ENV VITE_MOCK_PAY_ENABLED=${VITE_MOCK_PAY_ENABLED}

WORKDIR /app

# 优先使用 lockfile；新工程尚未生成 lockfile 时退化为 npm install。
COPY package*.json ./
RUN if [ -f package-lock.json ]; then \
      npm ci --no-audit --no-fund; \
    else \
      npm install --no-audit --no-fund; \
    fi

COPY . .
RUN npm run build

# 构建产物位于 /app/dist。
# Compose 的 mall-build 服务会把这里的 dist 复制到 mall-dist 共享卷后退出。
CMD ["sh", "-c", "echo 'mall-web image only builds /app/dist; use the Compose mall-build service.' >&2; exit 1"]
