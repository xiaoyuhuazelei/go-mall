// Package metrics 提供 Prometheus 指标采集。
//
// 设计原则：
//   - 指标是旁路：所有方法在 m == nil 时都是空操作，采集失败绝不影响主流程；
//   - 标签基数可控：HTTP 用路由模板而不是原始 path，避免 /orders/1、/orders/2 打爆时间序列；
//   - 一个 Registry 管全部指标，方便单测/多实例场景避免全局注册表冲突。
package metrics

import (
	"net/http"
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics 全部业务指标。nil 表示指标未启用。
type Metrics struct {
	reg *prometheus.Registry

	httpRequests *prometheus.CounterVec
	httpDuration *prometheus.HistogramVec
	httpInFlight prometheus.Gauge

	cacheRequests *prometheus.CounterVec

	ordersCreated  *prometheus.CounterVec
	ordersCanceled *prometheus.CounterVec
	ordersPaid     prometheus.Counter

	gateDecisions *prometheus.CounterVec
	gateErrors    *prometheus.CounterVec

	reconcileFixed prometheus.Counter
	reconcileRun   prometheus.Histogram
	reconcileLast  prometheus.Gauge

	mqMessages  *prometheus.CounterVec
	mqConsume   prometheus.Histogram
	rateLimited *prometheus.CounterVec
}

// New 构造指标集合；enabled=false 返回 nil，调用方按「未启用」处理。
func New(enabled bool) *Metrics {
	if !enabled {
		return nil
	}

	reg := prometheus.NewRegistry()
	m := &Metrics{
		reg: reg,
		httpRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "mall",
			Name:      "http_requests_total",
			Help:      "HTTP 请求总数",
		}, []string{"method", "route", "status"}),
		httpDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "mall",
			Name:      "http_request_duration_seconds",
			Help:      "HTTP 请求耗时",
			Buckets:   []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 5},
		}, []string{"method", "route"}),
		httpInFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "mall",
			Name:      "http_in_flight_requests",
			Help:      "当前正在处理的请求数",
		}),
		cacheRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "mall",
			Name:      "cache_requests_total",
			Help:      "缓存访问次数（hit / miss）",
		}, []string{"cache", "result"}),
		ordersCreated: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "mall",
			Name:      "orders_created_total",
			Help:      "下单结果计数",
		}, []string{"result"}),
		ordersCanceled: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "mall",
			Name:      "orders_canceled_total",
			Help:      "订单取消次数（用户主动 / 超时）",
		}, []string{"trigger"}),
		ordersPaid: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "mall",
			Name:      "orders_paid_total",
			Help:      "支付成功订单数",
		}),
		gateDecisions: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "mall",
			Name:      "stock_gate_decisions_total",
			Help:      "库存闸门裁决次数",
		}, []string{"op", "decision"}),
		gateErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "mall",
			Name:      "stock_gate_errors_total",
			Help:      "库存闸门 Redis 调用失败次数",
		}, []string{"op"}),
		reconcileFixed: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "mall",
			Name:      "stock_reconcile_fixed_total",
			Help:      "对账修正的 key 数",
		}),
		reconcileRun: prometheus.NewHistogram(prometheus.HistogramOpts{
			Namespace: "mall",
			Name:      "stock_reconcile_run_seconds",
			Help:      "单轮对账耗时",
			Buckets:   []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10},
		}),
		reconcileLast: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "mall",
			Name:      "stock_reconcile_last_success_timestamp",
			Help:      "最后一轮对账成功的 Unix 时间戳",
		}),
		mqMessages: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "mall",
			Name:      "mq_messages_total",
			Help:      "RocketMQ 收发消息数",
		}, []string{"role", "result"}),
		mqConsume: prometheus.NewHistogram(prometheus.HistogramOpts{
			Namespace: "mall",
			Name:      "mq_consume_seconds",
			Help:      "超时消息处理耗时",
			Buckets:   []float64{0.001, 0.005, 0.01, 0.05, 0.1, 0.5, 1, 2, 5},
		}),
		rateLimited: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "mall",
			Name:      "ratelimit_rejected_total",
			Help:      "被限流拒绝的请求数",
		}, []string{"scope"}),
	}

	reg.MustRegister(
		m.httpRequests, m.httpDuration, m.httpInFlight,
		m.cacheRequests,
		m.ordersCreated, m.ordersCanceled, m.ordersPaid,
		m.gateDecisions, m.gateErrors,
		m.reconcileFixed, m.reconcileRun, m.reconcileLast,
		m.mqMessages, m.mqConsume,
		m.rateLimited,
		// 进程与运行时指标：排查 goroutine 泄漏、内存、GC 用
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return m
}

// Handler 返回可以直接挂到 HTTP 服务上的 /metrics 处理器。
func (m *Metrics) Handler() http.Handler {
	if m == nil {
		return http.NotFoundHandler()
	}
	return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{})
}

// ObserveHTTP 记录一次请求。route 必须是路由模板（如 /api/v1/products/:id）。
func (m *Metrics) ObserveHTTP(method, route string, status int, seconds float64) {
	if m == nil {
		return
	}
	statusText := strconv.Itoa(status)
	m.httpRequests.WithLabelValues(method, route, statusText).Inc()
	m.httpDuration.WithLabelValues(method, route).Observe(seconds)
}

// IncInFlight / DecInFlight 维护并发请求数。
func (m *Metrics) IncInFlight() {
	if m == nil {
		return
	}
	m.httpInFlight.Inc()
}

func (m *Metrics) DecInFlight() {
	if m == nil {
		return
	}
	m.httpInFlight.Dec()
}

// CacheRequest 记录一次缓存访问，cache 取 product_detail / product_list。
func (m *Metrics) CacheRequest(cache, result string) {
	if m == nil {
		return
	}
	m.cacheRequests.WithLabelValues(cache, result).Inc()
}

// OrderCreated 记录下单结果：success / out_of_stock / error。
func (m *Metrics) OrderCreated(result string) {
	if m == nil {
		return
	}
	m.ordersCreated.WithLabelValues(result).Inc()
}

// OrderCanceled 记录取消来源：user / timeout。
func (m *Metrics) OrderCanceled(trigger string) {
	if m == nil {
		return
	}
	m.ordersCanceled.WithLabelValues(trigger).Inc()
}

// OrderPaid 记录一次支付成功。
func (m *Metrics) OrderPaid() {
	if m == nil {
		return
	}
	m.ordersPaid.Inc()
}

// GateDecision 记录闸门裁决：op=acquire/release，decision 见调用点。
func (m *Metrics) GateDecision(op, decision string) {
	if m == nil {
		return
	}
	m.gateDecisions.WithLabelValues(op, decision).Inc()
}

// GateError 记录闸门 Redis 失败（fail-open 时也要记，便于观察 Redis 健康度）。
func (m *Metrics) GateError(op string) {
	if m == nil {
		return
	}
	m.gateErrors.WithLabelValues(op).Inc()
}

// ReconcileRun 记录一轮对账：修正条数与耗时；failed=false 时刷新最后成功时间。
func (m *Metrics) ReconcileRun(fixed int, seconds float64, success bool, now int64) {
	if m == nil {
		return
	}
	m.reconcileRun.Observe(seconds)
	if fixed > 0 {
		m.reconcileFixed.Add(float64(fixed))
	}
	if success {
		m.reconcileLast.Set(float64(now))
	}
}

// MQMessage 记录一条 MQ 消息：role=produce/consume，result=success/error。
func (m *Metrics) MQMessage(role, result string) {
	if m == nil {
		return
	}
	m.mqMessages.WithLabelValues(role, result).Inc()
}

// MQConsume 记录一次消费处理耗时。
func (m *Metrics) MQConsume(seconds float64) {
	if m == nil {
		return
	}
	m.mqConsume.Observe(seconds)
}

// RateLimited 记录一次限流拒绝：scope=login/order。
func (m *Metrics) RateLimited(scope string) {
	if m == nil {
		return
	}
	m.rateLimited.WithLabelValues(scope).Inc()
}
