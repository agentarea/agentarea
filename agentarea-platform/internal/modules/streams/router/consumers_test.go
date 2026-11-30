package router

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
)

type downBroker struct{ events.Broker }

func (downBroker) LastID(context.Context, string) (string, error) {
	return "", errors.New("dial tcp 10.0.0.1:6379: connect: no route to host")
}

// With Redis down the router waits for it instead of ending the process.
func TestFollowChangesWaitsForAnUnreachableBroker(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	r := New(Deps{Broker: downBroker{}, Log: slog.Default()})
	if err := r.FollowChanges(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("FollowChanges = %v, want it to wait until the context ends", err)
	}
}
