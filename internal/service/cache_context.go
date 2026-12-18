package service

import (
	"context"
	"time"
)

// detachedSideEffectContext lets post-commit cache invalidation finish even if the
// client disconnects after the database transaction has committed. The short
// timeout prevents a Redis outage from keeping request goroutines alive.
func detachedSideEffectContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(parent), 2*time.Second)
}
