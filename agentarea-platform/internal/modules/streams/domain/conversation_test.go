package domain

import (
	"encoding/json"
	"testing"
)

const slackConversation = `{
  "echo": [
    {"value": "{body:event.app_id|event.bot_profile.app_id}", "equals": "{body:api_app_id}"},
    {"value": "{body:event.user}", "equals": "{body:authorizations.0.user_id}"}
  ],
  "ignore": [{"value": "{body:event.subtype}", "in": ["channel_join", "message_changed"]}],
  "opens": [
    {"value": "{body:event.type}", "equals": "app_mention"},
    {"value": "{body:event.channel_type}", "equals": "im"},
    {"value": "{body:event.text}", "contains": "<@{body:authorizations.0.user_id}>"},
    {"value": "{body:command}", "present": true}
  ],
  "bot": [{"value": "{body:event.bot_id}", "present": true}],
  "bot_turns": 3
}`

func slackBody(event map[string]any) map[string]any {
	return map[string]any{
		"api_app_id":     "A1",
		"authorizations": []any{map[string]any{"user_id": "UBOT"}},
		"event":          event,
	}
}

func TestAConversationTellsEachTurnOfAChat(t *testing.T) {
	var c Conversation
	if err := json.Unmarshal([]byte(slackConversation), &c); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		event map[string]any
		want  Turn
		bot   bool
	}{
		{"its own reply", map[string]any{"type": "message", "app_id": "A1", "bot_id": "B1", "text": "hi"}, TurnEcho, true},
		{"its own bot user", map[string]any{"type": "message", "user": "UBOT", "text": "hi"}, TurnEcho, false},
		{"a join notice", map[string]any{"type": "message", "subtype": "channel_join", "user": "U1"}, TurnIgnored, false},
		{"a mention", map[string]any{"type": "app_mention", "user": "U1", "text": "<@UBOT> hi"}, TurnOpens, false},
		{"the message event of a mention", map[string]any{"type": "message", "user": "U1", "text": "hey <@UBOT> hi"}, TurnOpens, false},
		{"a direct message", map[string]any{"type": "message", "channel_type": "im", "user": "U1", "text": "hi"}, TurnOpens, false},
		{"chatter in the channel", map[string]any{"type": "message", "channel_type": "channel", "user": "U1", "text": "lunch?"}, TurnFollows, false},
		{"another app's bot", map[string]any{"type": "message", "app_id": "A2", "bot_id": "B2", "text": "<@UBOT> ping"}, TurnOpens, true},
	} {
		tpl := TemplateContext{Body: slackBody(tc.event)}
		if got := c.Turn(tpl); got != tc.want {
			t.Errorf("%s: turn = %v want %v", tc.name, got, tc.want)
		}
		if got := c.ByBot(tpl); got != tc.bot {
			t.Errorf("%s: by bot = %v want %v", tc.name, got, tc.bot)
		}
	}
	command := TemplateContext{Body: map[string]any{"command": "/ask", "text": "hi"}}
	if got := c.Turn(command); got != TurnOpens {
		t.Errorf("a slash command: turn = %v", got)
	}
}

func TestAConversationWithNoOpenersLetsEveryTurnOpen(t *testing.T) {
	var c Conversation
	if err := json.Unmarshal([]byte(`{"echo": [{"value": "{body:from}", "equals": "me"}]}`), &c); err != nil {
		t.Fatal(err)
	}
	if got := c.Turn(TemplateContext{Body: map[string]any{"from": "you"}}); got != TurnOpens {
		t.Fatalf("turn = %v", got)
	}
}

func TestAConditionNamesExactlyOneTest(t *testing.T) {
	for _, raw := range []string{
		`{"echo": [{"value": "{body:a}"}]}`,
		`{"echo": [{"value": "{body:a}", "equals": "x", "in": ["y"]}]}`,
		`{"echo": [{"equals": "x"}]}`,
		`{"bot_turns": -1}`,
		`{"unknown": true}`,
	} {
		var c Conversation
		if err := json.Unmarshal([]byte(raw), &c); err == nil {
			t.Errorf("%s was accepted", raw)
		}
	}
}

func TestTheShippedSlackEntryHoldsAConversation(t *testing.T) {
	e := shippedEntries(t)["slack"]
	if e.Conversation == nil || len(e.Conversation.Echo) == 0 || len(e.Conversation.Opens) == 0 || e.Conversation.BotTurns == 0 {
		t.Fatalf("slack conversation = %+v", e.Conversation)
	}
	// Editing its live message makes Slack send message_changed with the app under event.message.
	for _, ev := range []map[string]any{
		{"type": "message", "subtype": "message_changed", "message": map[string]any{"app_id": "A1", "bot_id": "B1", "text": "edited"}},
		{"type": "message", "subtype": "message_changed", "message": map[string]any{"user": "UBOT", "text": "edited"}},
		{"type": "message", "subtype": "message_deleted", "previous_message": map[string]any{"app_id": "A1", "text": "gone"}},
	} {
		if got := e.Conversation.Turn(slackTurn(ev)); got != TurnEcho {
			t.Errorf("its own edit %v: turn = %v", ev, got)
		}
	}
}

func slackTurn(event map[string]any) TemplateContext { return TemplateContext{Body: slackBody(event)} }

func TestTheConversationGateLetsThroughOnlyTurnsTheAgentShouldAnswer(t *testing.T) {
	var c Conversation
	if err := json.Unmarshal([]byte(slackConversation), &c); err != nil {
		t.Fatal(err)
	}
	mention := slackTurn(map[string]any{"type": "app_mention", "user": "U1", "text": "<@UBOT> hi"})
	person := slackTurn(map[string]any{"type": "message", "user": "U1", "text": "and then?"})
	reply := slackTurn(map[string]any{"type": "message", "app_id": "A1", "bot_id": "B1", "text": "answer"})
	otherBot := slackTurn(map[string]any{"type": "message", "app_id": "A2", "bot_id": "B2", "text": "more"})
	join := slackTurn(map[string]any{"type": "message", "subtype": "channel_join", "user": "U2"})
	// history is newest first, as the session's events are read.
	for _, tc := range []struct {
		name       string
		event      TemplateContext
		conversing bool
		history    []TemplateContext
		refused    bool
	}{
		{"its own reply never comes back", reply, true, nil, true},
		{"its own reply, even to a trigger that holds no conversation", reply, false, nil, true},
		{"a join notice", join, true, nil, true},
		{"a join notice to a trigger that holds no conversation", join, false, nil, false},
		{"a mention opens", mention, true, nil, false},
		{"a follow-up with nothing open", person, true, nil, true},
		{"a follow-up in an open thread", person, true, []TemplateContext{reply, mention}, false},
		{"a follow-up to a trigger that holds no conversation", person, false, nil, false},
		{"another bot in an open thread", otherBot, true, []TemplateContext{reply, mention}, false},
		{"the third bot turn in a row", otherBot, true, []TemplateContext{reply, otherBot, reply, otherBot, reply, mention}, false},
		{"the fourth bot turn in a row", otherBot, true, []TemplateContext{reply, otherBot, reply, otherBot, reply, otherBot, mention}, true},
		{"a person resets the bot turns", otherBot, true, []TemplateContext{reply, person, otherBot, otherBot, otherBot, mention}, false},
		{"a join does not reset them", otherBot, true, []TemplateContext{join, otherBot, otherBot, otherBot, mention}, true},
	} {
		loaded := false
		got, err := c.Refusal(tc.event, tc.conversing, func(yield func(TemplateContext, error) bool) {
			loaded = true
			for _, e := range tc.history {
				if !yield(e, nil) {
					return
				}
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		if (got != "") != tc.refused {
			t.Errorf("%s: refusal = %q", tc.name, got)
		}
		if tc.history == nil && loaded && !tc.refused {
			t.Errorf("%s: read the session for nothing", tc.name)
		}
	}
}

func TestTheGateReadsAsFarBackAsTheOpener(t *testing.T) {
	var c Conversation
	if err := json.Unmarshal([]byte(slackConversation), &c); err != nil {
		t.Fatal(err)
	}
	person := slackTurn(map[string]any{"type": "message", "user": "U1", "text": "and then?"})
	mention := slackTurn(map[string]any{"type": "app_mention", "user": "U1", "text": "<@UBOT> hi"})
	read := 0
	got, err := c.Refusal(person, true, func(yield func(TemplateContext, error) bool) {
		for i := range 500 {
			e := person
			if i == 499 {
				e = mention
			}
			read++
			if !yield(e, nil) {
				return
			}
		}
	})
	if err != nil || got != "" {
		t.Fatalf("a follow-up 500 events after its opener: %q %v", got, err)
	}
	if read != 500 {
		t.Fatalf("read %d events", read)
	}
}
