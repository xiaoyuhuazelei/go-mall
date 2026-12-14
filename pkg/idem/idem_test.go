package idem_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"mall/pkg/idem"
)

// newStore 用 miniredis 起一个真实执行 Lua 的 Redis，避免单测依赖容器。
func newStore(t *testing.T) *idem.Store {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return idem.New(rdb, "mall", time.Hour, time.Minute)
}

func TestBeginOnceThenInFlight(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	state, token, orderNo, err := store.Begin(ctx, 1, "k1")
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	if state != idem.StateAcquired {
		t.Fatalf("首次 Begin state=%d, want %d", state, idem.StateAcquired)
	}
	if token == "" {
		t.Fatal("抢到锁时应返回非空 token")
	}
	if orderNo != "" {
		t.Fatalf("首次 Begin 不应有订单号，got %q", orderNo)
	}

	// 同一 key 的第二个请求：处理中
	state, _, _, err = store.Begin(ctx, 1, "k1")
	if err != nil {
		t.Fatalf("Begin(2): %v", err)
	}
	if state != idem.StateInFlight {
		t.Fatalf("第二次 Begin state=%d, want %d", state, idem.StateInFlight)
	}

	// 不同用户用同一个 key 互不影响
	state, _, _, err = store.Begin(ctx, 2, "k1")
	if err != nil {
		t.Fatalf("Begin(other user): %v", err)
	}
	if state != idem.StateAcquired {
		t.Fatalf("另一个用户 state=%d, want %d", state, idem.StateAcquired)
	}
}

func TestCompleteMakesItDone(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	_, token, _, err := store.Begin(ctx, 1, "k2")
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	if err := store.Complete(ctx, 1, "k2", token, "M20260101001"); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	state, _, orderNo, err := store.Begin(ctx, 1, "k2")
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	if state != idem.StateDone {
		t.Fatalf("state=%d, want %d", state, idem.StateDone)
	}
	if orderNo != "M20260101001" {
		t.Fatalf("orderNo=%q, want M20260101001", orderNo)
	}
}

func TestAbortOnlyOwnToken(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	_, token, _, err := store.Begin(ctx, 1, "k3")
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}

	// 拿别人的 token 释放：不能生效（这正是并发下会误删别人进度的场景）
	if err := store.Abort(ctx, 1, "k3", "P:someone-else"); err != nil {
		t.Fatalf("Abort(other): %v", err)
	}
	if state, _, _, _ := store.Begin(ctx, 1, "k3"); state != idem.StateInFlight {
		t.Fatalf("误删检查失败: state=%d, want %d", state, idem.StateInFlight)
	}

	// 自己的 token 才能释放
	if err := store.Abort(ctx, 1, "k3", token); err != nil {
		t.Fatalf("Abort(own): %v", err)
	}
	if state, _, _, _ := store.Begin(ctx, 1, "k3"); state != idem.StateAcquired {
		t.Fatalf("释放后应能重新抢到: state=%d, want %d", state, idem.StateAcquired)
	}
}

func TestCompleteWithWrongTokenKeepsRecord(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	_, token, _, _ := store.Begin(ctx, 1, "k4")
	if err := store.Complete(ctx, 1, "k4", token, "M1"); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	// 另一个（没抢到锁的）请求回填：不能覆盖已有订单号
	if err := store.Complete(ctx, 1, "k4", "P:other", "M2"); err != nil {
		t.Fatalf("Complete(wrong token): %v", err)
	}

	_, _, orderNo, _ := store.Begin(ctx, 1, "k4")
	if orderNo != "M1" {
		t.Fatalf("orderNo=%q, want M1", orderNo)
	}
}

func TestRememberAndForget(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	// 唯一索引冲突后回查成功：补写结果
	if err := store.Remember(ctx, 1, "k5", "M20260101002"); err != nil {
		t.Fatalf("Remember: %v", err)
	}
	state, _, orderNo, _ := store.Begin(ctx, 1, "k5")
	if state != idem.StateDone || orderNo != "M20260101002" {
		t.Fatalf("Remember 后 state=%d orderNo=%q", state, orderNo)
	}

	// Redis 说完成但库里没有：删掉脏记录，让客户端重试
	if err := store.Forget(ctx, 1, "k5"); err != nil {
		t.Fatalf("Forget: %v", err)
	}
	if state, _, _, _ := store.Begin(ctx, 1, "k5"); state != idem.StateAcquired {
		t.Fatalf("Forget 后 state=%d, want %d", state, idem.StateAcquired)
	}
}

// TestNilStoreFailOpen 未启用（Redis 不可用）时，所有操作退化为放行，不能 panic。
func TestNilStoreFailOpen(t *testing.T) {
	var store *idem.Store
	ctx := context.Background()

	state, token, _, err := store.Begin(ctx, 1, "k6")
	if err != nil || state != idem.StateAcquired || token != "" {
		t.Fatalf("nil store Begin = (%d, %q, %v), want (0, \"\", nil)", state, token, err)
	}
	if err := store.Complete(ctx, 1, "k6", "", "M1"); err != nil {
		t.Fatalf("nil store Complete: %v", err)
	}
	if err := store.Abort(ctx, 1, "k6", ""); err != nil {
		t.Fatalf("nil store Abort: %v", err)
	}
	if err := store.Remember(ctx, 1, "k6", "M1"); err != nil {
		t.Fatalf("nil store Remember: %v", err)
	}
	if err := store.Forget(ctx, 1, "k6"); err != nil {
		t.Fatalf("nil store Forget: %v", err)
	}
}
