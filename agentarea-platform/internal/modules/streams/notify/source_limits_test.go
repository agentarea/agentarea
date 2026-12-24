package notify_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/notify"
)

func (r *rig) Owner(context.Context, string) (string, bool, error) { return "olga", true, nil }

func (r *rig) limit(kind, of string) events.IntegrationEvent {
	return r.event(kind, "", map[string]any{"stream_id": uuid.NewString(), "stream_name": "Orders", "source_name": "GitHub",
		"created_by": "alice", "limit_of": of, "used": float64(10000), "limit": float64(10000)})
}

func (r *rig) handleLimit(e events.IntegrationEvent) error {
	h := notify.SourceLimits{Owners: r, Graph: r, Slugs: r, Mail: r, Sent: r, AppURL: "https://app.example.test/", Log: slog.New(slog.DiscardHandler)}
	return h.Handle(context.Background(), e)
}

func TestASourcesLimitIsMailedToWhoAddedItAndAWorkspacesToItsOwner(t *testing.T) {
	r := newRig(t)
	r.readers["User:olga"] = true
	near, reached := r.limit(events.SourceQuotaNear, "source"), r.limit(events.SourceQuotaReached, "workspace")
	for _, e := range []events.IntegrationEvent{near, near, reached} {
		if err := r.handleLimit(e); err != nil {
			t.Fatal(err)
		}
	}
	if len(r.mail) != 2 || r.mail[0].to != "alice" || r.mail[1].to != "olga" {
		t.Fatalf("%+v", r.mail)
	}
	m := r.mail[0].mail
	if m.Subject != "“Orders” is close to its daily event limit" ||
		!strings.HasPrefix(m.Text, "GitHub sent 10000 events to “Orders” in the last 24 hours. The limit is 10000.") ||
		!strings.Contains(m.Text, "https://app.example.test/w/acme/events/") {
		t.Fatalf("%+v", m)
	}
	if m := r.mail[1].mail; m.Subject != "Your workspace reached its daily event limit" || !strings.Contains(m.Text, "refused now") {
		t.Fatalf("%+v", m)
	}
}

func TestALimitIsNotMailedToWhoMayNotReadTheStream(t *testing.T) {
	r := newRig(t)
	r.readers = map[string]bool{}
	if err := r.handleLimit(r.limit(events.SourceQuotaReached, "source")); err != nil || len(r.mail) != 0 {
		t.Fatalf("%v %+v", err, r.mail)
	}
	r.down = errors.New("graph unreachable")
	if err := r.handleLimit(r.limit(events.SourceQuotaReached, "source")); !errors.Is(err, r.down) {
		t.Fatalf("an unreachable graph was taken for an answer: %v", err)
	}
}
