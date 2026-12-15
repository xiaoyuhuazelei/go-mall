# syntax=docker/dockerfile:1

# ---------- 构建阶段 ----------
FROM golang:1.26-alpine AS builder

WORKDIR /src

# 先拷依赖清单，利用镜像层缓存：只改业务代码时不会重新下载依赖
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ENV CGO_ENABLED=0 GOOS=linux
RUN go build -trimpath -ldflags="-s -w" -o /out/mall ./cmd/api

# ---------- 运行阶段 ----------
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -u 10001 mall \
    && mkdir -p /app/logs \
    && chown -R mall:mall /app

WORKDIR /app

COPY --from=builder --chown=mall:mall /out/mall /app/mall
# 镜像内置一份默认配置，运行时用环境变量覆盖（MALL_MYSQL_HOST 等）
COPY --from=builder --chown=mall:mall /src/config/config.example.yaml /app/config/config.yaml

USER mall

EXPOSE 8080

ENTRYPOINT ["/app/mall", "-config", "/app/config/config.yaml"]
