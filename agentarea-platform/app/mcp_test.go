package app

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	kevents "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
)

func TestMCPRefusesMissingRuntimeConfiguration(t *testing.T) {
	b, _ := quiet()
	b.lookup = mapLookup(dbVars)
	err := b.Run(context.Background(), []string{"mcp"})
	if err == nil || errors.Is(err, ErrNotImplemented) || b.exitCode(err) != 1 {
		t.Fatalf("got %v", err)
	}
	for _, name := range []string{"AGENTAREA_MCP_GATEWAY_SECRET", "AGENTAREA_MCP_LEASE_TTL", "AGENTAREA_MCP_IDLE_TIMEOUT", "AGENTAREA_MCP_TUNNEL_SECRET"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error does not name %s: %v", name, err)
		}
	}
}

type recordedSubscription struct {
	topics []string
	group  string
	dlq    string
	h      kevents.Handler
}

func (r *recordedSubscription) SubscribeMany(_ context.Context, topics []string, group string, h kevents.Handler,
	dlq string, _ kevents.Handler) (kevents.Subscription, error) {
	r.topics, r.group, r.dlq, r.h = topics, group, dlq, h
	return stopped{}, nil
}

type stopped struct{}

func (stopped) Stop(context.Context) error { return nil }

func TestTheSandboxManagerReadsTaskEventsInItsOwnGroup(t *testing.T) {
	sub := &recordedSubscription{}
	var seen []string
	c := sandboxTaskFacts(sub, func(_ context.Context, e kevents.IntegrationEvent) error {
		seen = append(seen, e.Type)
		return nil
	}, slog.New(slog.DiscardHandler))
	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Stop(context.Background()) }()
	if len(sub.topics) != 1 || sub.topics[0] != kevents.TaskEvents || sub.group != kevents.SandboxesGroup ||
		sub.dlq != kevents.DeadLetterTopic(kevents.TaskEvents, kevents.SandboxesGroup) {
		t.Fatalf("subscribed %v as %s (dlq %s)", sub.topics, sub.group, sub.dlq)
	}
	if err := sub.h(context.Background(), kevents.IntegrationEvent{Type: "task.completed"}); err != nil || len(seen) != 1 {
		t.Fatalf("handled %v: %v", seen, err)
	}
}

func TestMCPHostRefusesTheDataPlaneBackend(t *testing.T) {
	b, _ := quiet()
	b.lookup = mapLookup(map[string]string{"AGENTAREA_MCP_MODE": "dataplane", "AGENTAREA_MCP_BACKEND": "dataplane"})
	err := b.Run(context.Background(), []string{"mcp"})
	if err == nil || !strings.Contains(err.Error(), "AGENTAREA_MCP_BACKEND") {
		t.Fatalf("got %v", err)
	}
}
