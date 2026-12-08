package workflows

import "testing"

func TestQueuedMessageKeepsItsSender(t *testing.T) {
	m := QueuedMessage{Content: "event", Sender: map[string]string{"type": "stream", "id": "m1", "name": "client-inbox"}}.message()
	sender, _ := m.Meta["sender"].(map[string]any)
	if m.Role != "user" || sender["type"] != "stream" || sender["name"] != "client-inbox" {
		t.Fatalf("message = %+v", m)
	}
	if plain := (QueuedMessage{Content: "hi"}).message(); plain.Meta != nil {
		t.Fatalf("a message without a sender carries meta: %+v", plain.Meta)
	}
	if nudge := platformNudge("go on"); nudge.Meta["sender"].(map[string]any)["type"] != "platform" {
		t.Fatalf("nudge = %+v", nudge)
	}
}
