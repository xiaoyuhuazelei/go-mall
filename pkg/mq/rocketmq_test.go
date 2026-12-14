package mq

import (
	"testing"
	"time"
)

func TestDelayLevel(t *testing.T) {
	cases := []struct {
		name string
		in   time.Duration
		want int
	}{
		{"1 秒内用最小档", time.Second, 1},
		{"2 秒向上取 5s", 2 * time.Second, 2},
		{"正好 1 分钟", time.Minute, 5},
		{"25 分钟向上取 30m", 25 * time.Minute, 16},
		{"正好 30 分钟", 30 * time.Minute, 16},
		{"31 分钟取 1h", 31 * time.Minute, 17},
		{"2 小时封顶", 2 * time.Hour, 18},
		{"超过 2 小时仍用最高档", 3 * time.Hour, 18},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DelayLevel(c.in); got != c.want {
				t.Fatalf("DelayLevel(%v) = %d, want %d", c.in, got, c.want)
			}
		})
	}
}
