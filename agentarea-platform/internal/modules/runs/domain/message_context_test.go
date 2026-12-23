package domain

import "testing"

func TestTheContextOfAMessageReachesTheModelAndNotItsText(t *testing.T) {
	e := Entry{Kind: KindMessage, Role: "user", Content: "who owes us?", Meta: map[string]any{MetaContext: "## The chat"}}
	if got := e.AsMessage().Content; got != "who owes us?\n\n## The chat" {
		t.Errorf("the model reads %q", got)
	}
	_, data, _ := FeedEvent(e)
	if data["content"] != "who owes us?" || data["context"] != "## The chat" {
		t.Errorf("the transcript shows %+v", data)
	}
}
