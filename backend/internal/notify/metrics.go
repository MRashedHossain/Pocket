package notify

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"
)

// Stats counts what the notification system did since start-up. Read it
// with Snapshot; StartMetrics logs it every hour.
var Stats struct {
	Created     atomic.Int64 // notifications stored (all sources)
	PushSent    atomic.Int64 // push messages the push service accepted
	PushFailed  atomic.Int64 // push messages that failed (network or non-2xx)
	PushRemoved atomic.Int64 // subscriptions deleted after a 404 / 410
	PushDropped atomic.Int64 // pushes dropped because the queue was full
}

// Snapshot returns the counters as slog attributes.
func Snapshot() []any {
	return []any{
		"created", Stats.Created.Load(),
		"push_sent", Stats.PushSent.Load(),
		"push_failed", Stats.PushFailed.Load(),
		"push_removed", Stats.PushRemoved.Load(),
		"push_dropped", Stats.PushDropped.Load(),
	}
}

// StartMetrics logs the counters every `every` (and once more when ctx
// ends), until ctx ends. The channel closes when it stops.
func StartMetrics(ctx context.Context, every time.Duration) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				slog.Info("notify: metrics", Snapshot()...)
				return
			case <-t.C:
				slog.Info("notify: metrics", Snapshot()...)
			}
		}
	}()
	return done
}
