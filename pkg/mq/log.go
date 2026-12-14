package mq

import (
	"github.com/apache/rocketmq-client-go/v2/rlog"
)

// SetClientLogLevel 收敛 RocketMQ SDK 自身的日志级别。
//
// SDK 默认是 info，会持续打印心跳类日志，例如：
//
//	level=info msg="update offset to broker success" MessageQueue=... offset=3
//
// 这些是客户端内部行为，业务排查时有 zap 的业务日志和 Prometheus 指标就够，
// 所以默认调到 warn，只在 SDK 真正报警时才输出；需要抓消费细节时把
// mq.log_level 调成 debug 即可。
func SetClientLogLevel(level string) {
	// 空值交给 rlog 自己处理（等价于不修改）
	rlog.SetLogLevel(level)
}
