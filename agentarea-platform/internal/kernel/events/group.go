package events

import (
	"context"
	"log/slog"
	"time"
)

const groupRetryFirst = time.Second

// EnsureGroupRetrying creates group on stream, waiting out an unreachable
// broker with backoff, so a consumer started while Redis is down waits for
// it instead of ending the process. It fails only when ctx ends.
func EnsureGroupRetrying(ctx context.Context, b Broker, stream, group, start string, log *slog.Logger) error {
	wait := groupRetryFirst
	for {
		err := b.EnsureGroup(ctx, stream, group, start)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log.WarnContext(ctx, "consumer group not created yet", "stream", stream, "group", group, "retry_in", wait, "error", err)
		sleep(ctx, wait)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		wait = min(wait*2, 30*time.Second)
	}
}
