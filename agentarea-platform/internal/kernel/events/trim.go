package events

import (
	"context"
	"log/slog"
	"time"
)

const trimInterval = time.Minute

// Trimmer frees the broker of entries every configured group has handled. Without it a topic holds
// BusRetention of traffic whether it was handled or not, so the broker's memory, not the consumers,
// would bound how many events a deployment takes.
type Trimmer struct {
	Broker Broker
	Routes []GroupRoute
	Log    *slog.Logger
}

// Run trims every trimInterval until ctx ends. Replicas may trim at once: a second trim finds
// nothing.
func (t Trimmer) Run(ctx context.Context) error {
	tick := time.NewTicker(trimInterval)
	defer tick.Stop()
	for {
		t.Pass(ctx)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// Pass trims each stream of the routes once.
func (t Trimmer) Pass(ctx context.Context) {
	groups := map[string][]string{}
	var streams []string
	for _, r := range t.Routes {
		if _, ok := groups[r.Stream]; !ok {
			streams = append(streams, r.Stream)
		}
		groups[r.Stream] = append(groups[r.Stream], r.Group)
	}
	for _, s := range streams {
		n, err := t.Broker.TrimHandled(ctx, s, groups[s], HandledRetention)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			t.Log.ErrorContext(ctx, "Handled entries were not trimmed; the broker keeps them until they expire", "stream", s, "error", err)
		case n > 0:
			t.Log.DebugContext(ctx, "Trimmed handled entries", "stream", s, "count", n)
		}
	}
}
