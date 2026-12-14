// Package mq 封装 RocketMQ 的延迟消息生产与消费。
//
// 设计原则：MQ 只做加速，不做正确性依赖。生产者/消费者启动失败时返回 error，
// 由调用方降级（订单超时改由扫表兜底），主链路照常服务。
package mq

import (
	"context"
	"fmt"
	"time"

	"github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/apache/rocketmq-client-go/v2/producer"
)

// Message 业务消息体。
type Message struct {
	Key  string
	Body []byte
}

// Producer 延迟消息生产者。
type Producer interface {
	// SendDelay 发送延迟消息。
	// RocketMQ 4.x 只有 18 个固定延迟档位，delay 会被向上取整（宁可晚到，不可早到）。
	SendDelay(ctx context.Context, msg Message, delay time.Duration) error
	Shutdown() error
}

// Consumer 推送消费者。
type Consumer interface {
	Start() error
	Shutdown() error
}

// Handler 消费回调；返回 error 表示消费失败，RocketMQ 会按退避策略重投。
type Handler func(ctx context.Context, msg Message) error

// Config MQ 连接参数。
type Config struct {
	NameServer string
	Group      string
	Topic      string
	// DelayLevel > 0 时强制使用该档位，忽略 delay 参数（便于测试时固定档位）
	DelayLevel int
}

// delayLevels RocketMQ 4.x 的 18 个延迟档位，下标 0 对应 level 1。
var delayLevels = []time.Duration{
	time.Second, 5 * time.Second, 10 * time.Second, 30 * time.Second,
	time.Minute, 2 * time.Minute, 3 * time.Minute, 4 * time.Minute, 5 * time.Minute,
	6 * time.Minute, 7 * time.Minute, 8 * time.Minute, 9 * time.Minute, 10 * time.Minute,
	20 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour,
}

// DelayLevel 把目标延迟映射成 RocketMQ 档位（1 起）。
// 向上取整保证消息不会早于预期时间投递；超过 2h 时固定用最高档。
func DelayLevel(delay time.Duration) int {
	for i, d := range delayLevels {
		if delay <= d {
			return i + 1
		}
	}
	return len(delayLevels)
}

// ---------------------------------------------------------------------------
// Producer
// ---------------------------------------------------------------------------

type rocketProducer struct {
	p          rocketmq.Producer
	topic      string
	delayLevel int
}

// NewProducer 创建并启动生产者，失败由调用方决定降级。
func NewProducer(cfg Config) (Producer, error) {
	p, err := rocketmq.NewProducer(
		producer.WithNameServer([]string{cfg.NameServer}),
		producer.WithGroupName(cfg.Group),
		producer.WithRetry(2),
	)
	if err != nil {
		return nil, fmt.Errorf("创建 RocketMQ 生产者: %w", err)
	}
	if err := p.Start(); err != nil {
		return nil, fmt.Errorf("启动 RocketMQ 生产者: %w", err)
	}
	return &rocketProducer{p: p, topic: cfg.Topic, delayLevel: cfg.DelayLevel}, nil
}

func (p *rocketProducer) SendDelay(ctx context.Context, msg Message, delay time.Duration) error {
	m := primitive.NewMessage(p.topic, msg.Body)

	level := p.delayLevel
	if level <= 0 {
		level = DelayLevel(delay)
	}
	m.WithDelayTimeLevel(level)

	if _, err := p.p.SendSync(ctx, m); err != nil {
		return fmt.Errorf("发送延迟消息(level=%d): %w", level, err)
	}
	return nil
}

func (p *rocketProducer) Shutdown() error {
	return p.p.Shutdown()
}

// ---------------------------------------------------------------------------
// Consumer
// ---------------------------------------------------------------------------

type rocketConsumer struct {
	c rocketmq.PushConsumer
}

// NewConsumer 创建推送消费者并订阅 topic，调用 Start 后才开始消费。
func NewConsumer(cfg Config, handler Handler) (Consumer, error) {
	c, err := rocketmq.NewPushConsumer(
		consumer.WithNameServer([]string{cfg.NameServer}),
		consumer.WithGroupName(cfg.Group),
		consumer.WithConsumerModel(consumer.Clustering),
	)
	if err != nil {
		return nil, fmt.Errorf("创建 RocketMQ 消费者: %w", err)
	}

	err = c.Subscribe(cfg.Topic, consumer.MessageSelector{},
		func(ctx context.Context, msgs ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
			for _, m := range msgs {
				if err := handler(ctx, Message{Key: m.MsgId, Body: m.Body}); err != nil {
					// 返回 error 会让 RocketMQ 重投；处理逻辑必须幂等
					return consumer.ConsumeRetryLater, err
				}
			}
			return consumer.ConsumeSuccess, nil
		})
	if err != nil {
		return nil, fmt.Errorf("订阅 topic %s: %w", cfg.Topic, err)
	}
	return &rocketConsumer{c: c}, nil
}

func (c *rocketConsumer) Start() error {
	if err := c.c.Start(); err != nil {
		return fmt.Errorf("启动 RocketMQ 消费者: %w", err)
	}
	return nil
}

func (c *rocketConsumer) Shutdown() error {
	return c.c.Shutdown()
}
