package stock_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"mall/pkg/stock"
)

func newGate(t *testing.T) *stock.Gate {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return stock.New(rdb, "mall", time.Minute, nil)
}

func TestAcquireReleaseAndIdempotentRelease(t *testing.T) {
	gate := newGate(t)
	ctx := context.Background()

	if err := gate.Sync(ctx, 1, 5); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	items := []stock.Item{{ProductID: 1, Quantity: 2}}
	ok, err := gate.Acquire(ctx, "order-1", items)
	if err != nil || !ok {
		t.Fatalf("Acquire = (%v, %v), want (true, nil)", ok, err)
	}
	if avail, warmed, err := gate.Avail(ctx, 1); err != nil || !warmed || avail != 3 {
		t.Fatalf("Acquire 后 Avail = (%d, %v, %v), want (3, true, nil)", avail, warmed, err)
	}

	// 库存不够：明确拒绝，且不应扣减
	ok, err = gate.Acquire(ctx, "order-2", []stock.Item{{ProductID: 1, Quantity: 4}})
	if err != nil || ok {
		t.Fatalf("库存不足时 Acquire = (%v, %v), want (false, nil)", ok, err)
	}
	if avail, _, _ := gate.Avail(ctx, 1); avail != 3 {
		t.Fatalf("拒绝后 Avail = %d, want 3（不能扣）", avail)
	}

	// 释放回补
	if err := gate.Release(ctx, "order-1", items); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if avail, _, _ := gate.Avail(ctx, 1); avail != 5 {
		t.Fatalf("Release 后 Avail = %d, want 5", avail)
	}

	// 重复释放幂等：不能再加一次
	if err := gate.Release(ctx, "order-1", items); err != nil {
		t.Fatalf("Release(2): %v", err)
	}
	if avail, _, _ := gate.Avail(ctx, 1); avail != 5 {
		t.Fatalf("重复 Release 后 Avail = %d, want 5（幂等）", avail)
	}
}

// TestUnwarmedSkipped 未预热（Redis 里没有 avail key）时闸门放行，交给 MySQL 裁决。
func TestUnwarmedSkipped(t *testing.T) {
	gate := newGate(t)
	ctx := context.Background()

	ok, err := gate.Acquire(ctx, "order-x", []stock.Item{{ProductID: 99, Quantity: 1}})
	if err != nil || !ok {
		t.Fatalf("未预热商品 Acquire = (%v, %v), want (true, nil)", ok, err)
	}
	if _, warmed, _ := gate.Avail(ctx, 99); warmed {
		t.Fatal("未预热商品的 Avail 应返回 warmed=false")
	}
}

// TestDropRemovesAvail 下架/删除商品后清掉 Redis 可用量，避免对账把脏值写回。
func TestDropRemovesAvail(t *testing.T) {
	gate := newGate(t)
	ctx := context.Background()

	if err := gate.Sync(ctx, 7, 3); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if err := gate.Drop(ctx, 7); err != nil {
		t.Fatalf("Drop: %v", err)
	}
	if _, warmed, _ := gate.Avail(ctx, 7); warmed {
		t.Fatal("Drop 后 Avail 应返回 warmed=false")
	}
}

// TestNilGatePassthrough 未启用闸门时全部放行。
func TestNilGatePassthrough(t *testing.T) {
	var gate *stock.Gate
	ctx := context.Background()

	ok, err := gate.Acquire(ctx, "order-y", []stock.Item{{ProductID: 1, Quantity: 1}})
	if err != nil || !ok {
		t.Fatalf("nil gate Acquire = (%v, %v), want (true, nil)", ok, err)
	}
	if err := gate.Release(ctx, "order-y", []stock.Item{{ProductID: 1, Quantity: 1}}); err != nil {
		t.Fatalf("nil gate Release: %v", err)
	}
}
