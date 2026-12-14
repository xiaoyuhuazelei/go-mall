package service

import (
	"testing"
	"time"
)

// TestRefreshBucket 验证指数退避的区间：
// 第 n 次失败的等待 = min(1s*2^(n-1), 30s)，再叠加 50% 抖动（等量抖动）。
func TestRefreshBucket(t *testing.T) {
	cases := []struct {
		failures int
		min      time.Duration
		max      time.Duration
	}{
		{1, 500 * time.Millisecond, 1 * time.Second},
		{2, 1 * time.Second, 2 * time.Second},
		{3, 2 * time.Second, 4 * time.Second},
		{4, 4 * time.Second, 8 * time.Second},
		{5, 8 * time.Second, 16 * time.Second},
		{6, 15 * time.Second, 30 * time.Second},   // 32s 被上限截断
		{7, 15 * time.Second, 30 * time.Second},   // 封顶后保持 30s
		{100, 15 * time.Second, 30 * time.Second}, // 指数不会溢出
	}

	for _, c := range cases {
		for i := 0; i < 200; i++ {
			got := refreshBucket(c.failures)
			if got < c.min || got > c.max {
				t.Fatalf("refreshBucket(%d) = %v，期望落在 [%v, %v]",
					c.failures, got, c.min, c.max)
			}
		}
	}
}

// TestRefreshTimeoutFor 刷新超时必须严格小于锁租期，否则互斥会在数据库最慢时失效。
func TestRefreshTimeoutFor(t *testing.T) {
	cases := []struct {
		lockTTL time.Duration
		want    time.Duration
	}{
		{5 * time.Second, 3333333333 * time.Nanosecond}, // 5s*2/3，整除后的精确值
		{3 * time.Second, 2 * time.Second},
		{0, time.Second},  // 兜底
		{-1, time.Second}, // 兜底
	}

	for _, c := range cases {
		got := RefreshTimeoutFor(c.lockTTL)
		if got != c.want {
			t.Fatalf("RefreshTimeoutFor(%v) = %v，期望 %v", c.lockTTL, got, c.want)
		}
		if c.lockTTL > 0 && got >= c.lockTTL {
			t.Fatalf("刷新超时 %v 必须小于锁租期 %v", got, c.lockTTL)
		}
	}
}
