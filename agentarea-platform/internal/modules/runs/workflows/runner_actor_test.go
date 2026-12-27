package workflows

import (
	"slices"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

func TestAMonitoredEventDoesNotBecomeTheActorOfARunnerTurn(t *testing.T) {
	owner := &RunnerActor{Type: "user", ID: "u1"}
	queued := []QueuedMessage{
		{ID: "1", Content: "from the owner", Sender: map[string]string{"type": "user", "id": "u2"}},
		{ID: "2", Content: "an email", Sender: map[string]string{"type": api.SenderStream, "id": "m1"}},
	}
	if got := senderActor(queued, owner); got == nil || got.Type != "user" || got.ID != "u2" {
		t.Fatalf("actor = %+v", got)
	}
	if got := senderActor(queued[1:], owner); got != owner {
		t.Fatalf("a stream event alone made %+v the actor", got)
	}
}

func TestEveryMessageOfATurnNamesItsWriterOrNobody(t *testing.T) {
	got := sendersOf([]QueuedMessage{
		{Sender: map[string]string{"type": "user", "id": "u1"}},
		{Content: "a trigger's follow-up"},
		{Sender: map[string]string{"type": api.SenderStream, "id": "m1"}},
		{Sender: map[string]string{"type": api.SenderPlatform}},
		{Sender: map[string]string{"type": "user", "id": "u1"}},
	})
	if want := []RunnerActor{{Type: "user", ID: "u1"}, {}, {Type: api.SenderStream, ID: "m1"}}; !slices.Equal(got, want) {
		t.Fatalf("senders %+v, want %+v", got, want)
	}
}
