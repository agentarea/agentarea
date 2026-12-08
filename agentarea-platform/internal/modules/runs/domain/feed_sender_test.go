package domain

import "testing"

func TestFeedEventCarriesTheMessageSender(t *testing.T) {
	sender := map[string]any{"type": "stream", "name": "client-inbox"}
	_, data, ok := FeedEvent(Entry{Kind: KindMessage, Role: "user", Content: "x", Meta: map[string]any{"sender": sender}}, nil)
	if !ok || data["sender"] == nil {
		t.Fatalf("data = %+v", data)
	}
	_, plain, _ := FeedEvent(Entry{Kind: KindMessage, Role: "user", Content: "x"}, nil)
	if _, has := plain["sender"]; has {
		t.Fatalf("a message without a sender names one: %+v", plain)
	}
}
