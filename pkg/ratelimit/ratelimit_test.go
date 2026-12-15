package ratelimit_test

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"mall/pkg/ratelimit"
)

func newLimiter(t *testing.T) *ratelimit.Limiter {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return ratelimit.New(rdb, "mall")
}

func TestBurstThenReject(t *testing.T) {
	limiter := newLimiter(t)
	ctx := context.Background()
	rule := ratelimit.Rule{Rate: 1, Burst: 3}

	for i := 0; i < 3; i++ {
		ok, _, err := limiter.Allow(ctx, "login:ip:1.2.3.4", rule)
		if err != nil || !ok {
			t.Fatalf("第 %d 次应放行: ok=%v err=%v", i+1, ok, err)
		}
	}

	ok, remaining, err := limiter.Allow(ctx, "login:ip:1.2.3.4", rule)
	if err != nil {
		t.Fatalf("Allow: %v", err)
	}
	if ok {
		t.Fatal("令牌耗尽后应拒绝")
	}
	if remaining != 0 {
		t.Fatalf("remaining=%d, want 0", remaining)
	}
}

func TestDifferentKeysIsolated(t *testing.T) {
	limiter := newLimiter(t)
	ctx := context.Background()
	rule := ratelimit.Rule{Rate: 1, Burst: 1}

	if ok, _, _ := limiter.Allow(ctx, "order:user:1", rule); !ok {
		t.Fatal("用户 1 首次应放行")
	}
	if ok, _, _ := limiter.Allow(ctx, "order:user:1", rule); ok {
		t.Fatal("用户 1 第二次应拒绝")
	}
	if ok, _, _ := limiter.Allow(ctx, "order:user:2", rule); !ok {
		t.Fatal("用户 2 不应受用户 1 影响")
	}
}

// TestDisabledRuleAlwaysAllow 未配置限流规则时全部放行。
func TestDisabledRuleAlwaysAllow(t *testing.T) {
	limiter := newLimiter(t)
	ctx := context.Background()

	for i := 0; i < 100; i++ {
		ok, _, err := limiter.Allow(ctx, "login:ip:9.9.9.9", ratelimit.Rule{})
		if err != nil || !ok {
			t.Fatalf("规则未启用时应放行: ok=%v err=%v", ok, err)
		}
	}
}

// TestNilLimiterFailOpen 限流器未启用（Redis 不可用）时放行，不能 panic。
func TestNilLimiterFailOpen(t *testing.T) {
	var limiter *ratelimit.Limiter
	ok, remaining, err := limiter.Allow(context.Background(), "k", ratelimit.Rule{Rate: 1, Burst: 1})
	if err != nil || !ok || remaining != 0 {
		t.Fatalf("nil limiter = (%v, %d, %v), want (true, 0, nil)", ok, remaining, err)
	}
}
