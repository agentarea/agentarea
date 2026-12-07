package sandboxruntime

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontract"
)

func TestTheManagerStartsACommandAfterItsSandboxIsReadyAndBeforeItRuns(t *testing.T) {
	manager, provider := newTestManager(t)
	var at []string
	creates, starts := 0, 0
	ctx := sandboxcontract.WithStart(context.Background(), func(context.Context) error {
		starts++
		provider.mu.Lock()
		at, creates = slices.Clone(provider.events), provider.creates
		provider.mu.Unlock()
		return nil
	})
	if _, err := manager.ExecuteSandbox(ctx, limitedRequest); err != nil {
		t.Fatal(err)
	}
	provider.mu.Lock()
	events := slices.Clone(provider.events)
	provider.mu.Unlock()
	if starts != 1 || creates != 1 || slices.Contains(at, "execute-start") || !slices.Contains(events, "execute-start") {
		t.Fatalf("%d starts after %d creates and %v; ran %v", starts, creates, at, events)
	}
}

func TestTheManagerDoesNotStartACommandWhoseSandboxFailedToCreate(t *testing.T) {
	manager, provider := newTestManager(t)
	provider.createErr = fmt.Errorf("lifecycle request returned 403: forbidden: %w", ErrProviderRefused)
	called := false
	ctx := sandboxcontract.WithStart(context.Background(), func(context.Context) error { called = true; return nil })
	_, err := manager.ExecuteSandbox(ctx, limitedRequest)
	if !errors.Is(err, sandboxcontract.ErrNotStarted) || called {
		t.Fatalf("error %v, started %t", err, called)
	}
}

func TestTheManagerDoesNotRunACommandItCouldNotStart(t *testing.T) {
	manager, provider := newTestManager(t)
	ctx := sandboxcontract.WithStart(context.Background(), func(context.Context) error { return context.Canceled })
	_, err := manager.ExecuteSandbox(ctx, limitedRequest)
	provider.mu.Lock()
	ran := len(provider.executeIDs)
	provider.mu.Unlock()
	if !errors.Is(err, sandboxcontract.ErrNotStarted) || ran != 0 {
		t.Fatalf("error %v, %d runs", err, ran)
	}
}
