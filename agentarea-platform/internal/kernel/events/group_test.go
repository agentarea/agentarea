package events

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"
)

type unreachableBroker struct {
	Broker
	failures int
	calls    int
}

func (b *unreachableBroker) EnsureGroup(context.Context, string, string, string) error {
	b.calls++
	if b.calls <= b.failures {
		return errors.New("dial tcp 10.0.0.1:6379: connect: no route to host")
	}
	return nil
}

func TestEnsureGroupRetryingWaitsForTheBroker(t *testing.T) {
	b := &unreachableBroker{failures: 1}
	if err := EnsureGroupRetrying(context.Background(), b, "s", "g", "0", slog.Default()); err != nil {
		t.Fatal(err)
	}
	if b.calls != 2 {
		t.Fatalf("calls = %d, want 2", b.calls)
	}
}

func TestEnsureGroupRetryingEndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	err := EnsureGroupRetrying(ctx, &unreachableBroker{failures: 1 << 30}, "s", "g", "0", slog.Default())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
}

func TestSubscribeWithTheBrokerDownStillSubscribes(t *testing.T) {
	b := &unreachableBroker{failures: 1 << 30}
	bus := &Bus{broker: b, log: slog.Default()}
	sub, err := bus.Subscribe(context.Background(), "s", "g", func(context.Context, IntegrationEvent) error { return nil })
	if err != nil {
		t.Fatalf("subscribe with the broker down: %v", err)
	}
	_ = sub.Stop(context.Background())
}
