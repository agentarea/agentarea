package service

import (
	"encoding/json"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

func chatEvent(text string) (domain.Event, map[string]any) {
	session := "src-1:42"
	body := map[string]any{"message": map[string]any{"chat": map[string]any{"id": 42}, "text": text}}
	e := domain.Event{
		Kind: "message", EventKey: "update:9", ReceivedAt: time.Date(2026, 11, 24, 9, 12, 3, 0, time.UTC),
		SessionKey: &session,
		Data:       map[string]any{"body": body, "body_ref": nil, "headers": map[string]any{"x-forwarded-for": "10.0.0.1"}},
	}
	ev := StreamTriggerEvent(e, "Assistant", nil)
	data := make(map[string]any, len(ev.Data)+1)
	for k, v := range ev.Data {
		data[k] = v
	}
	data["text"] = text
	return e, data
}

func fireOn(t *testing.T, tr domain.Trigger, e domain.Event, data map[string]any) taskInput {
	t.Helper()
	ev := StreamTriggerEvent(e, "Assistant", nil)
	ev.Data = data
	in, asks, err := composeTaskInput(tr, data, &ev, nil)
	if err != nil || !asks {
		t.Fatalf("compose: asks=%v err=%v", asks, err)
	}
	return in
}

func assertEventKept(t *testing.T, in taskInput, data map[string]any) {
	t.Helper()
	if in.eventFile != triggerEventFileName || !domain.JSONEqual(in.eventData, data) {
		t.Errorf("the whole event stays with the task: %q %v", in.eventFile, in.eventData)
	}
	if in.followUp != "what can you do?" {
		t.Errorf("follow-up = %q", in.followUp)
	}
}

func TestAChatMessageWithoutTriggerTextIsExactlyTheMessage(t *testing.T) {
	e, data := chatEvent("what can you do?")
	in := fireOn(t, domain.Trigger{Name: "Telegram → Assistant", Type: "stream"}, e, data)
	if in.ask != "what can you do?" || in.message != "what can you do?" {
		t.Errorf("the task text is the message alone: ask %q message:\n%s", in.ask, in.message)
	}
	assertEventKept(t, in, data)
}

func TestAChatTriggersTextIsToldBesideTheMessage(t *testing.T) {
	e, data := chatEvent("what can you do?")
	tr := domain.Trigger{Name: "Assistant", Type: "stream", TaskParameters: map[string]any{"text": "Answer politely."}}
	in := fireOn(t, tr, e, data)
	in.chat = ChatContext{Opening: "## The chat", FollowUp: "## Since"}
	if in.message != "what can you do?" {
		t.Errorf("the task is what the person wrote, not:\n%s", in.message)
	}
	params := in.stamp(map[string]any{})
	if params[runsapi.ParamMessageContext] != "## How to handle this message\n\nAnswer politely.\n\n## The chat" ||
		params[runsapi.ParamFollowUpContext] != "## Since" {
		t.Errorf("told beside it: %q, with a follow-up: %q", params[runsapi.ParamMessageContext], params[runsapi.ParamFollowUpContext])
	}
	assertEventKept(t, in, data)
}

func TestASavedTaskKeepsItsAskOverAChatMessage(t *testing.T) {
	e, data := chatEvent("what can you do?")
	ev := StreamTriggerEvent(e, "Assistant", nil)
	ev.Data = data
	in, _, err := composeTaskInput(domain.Trigger{Type: "stream"}, data, &ev, &TaskDefinitionText{Description: "Answer politely."})
	if err != nil || in.message != "Answer politely.\n\n## Message\n\nwhat can you do?" || in.instructions != "" {
		t.Errorf("a saved task, whose result may be checked against its ask: %v\n%s", err, in.message)
	}
}

func TestAnEventWithoutTextKeepsItsEventBlock(t *testing.T) {
	e, data := chatEvent("")
	delete(data, "text")
	e.SessionKey = nil
	tr := domain.Trigger{Name: "Deploys", Type: "stream", TaskParameters: map[string]any{"text": "Check the deploy."}}
	in := fireOn(t, tr, e, data)
	for _, want := range []string{"Check the deploy.\n\n## What started this run", "- Event key: \"update:9\"", "```json", "x-forwarded-for"} {
		if !strings.Contains(in.message, want) {
			t.Errorf("message lacks %q:\n%s", want, in.message)
		}
	}
	if in.eventFile != "" {
		t.Errorf("a small event stays inline, got file %q", in.eventFile)
	}
}

func TestATextOutsideAConversationKeepsItsEventBlock(t *testing.T) {
	e, data := chatEvent("Fix the login bug")
	e.SessionKey = nil
	in := fireOn(t, domain.Trigger{Name: "PRs", Type: "stream", TaskParameters: map[string]any{"text": "Review it."}}, e, data)
	if !strings.Contains(in.message, "## What started this run") || !strings.Contains(in.message, "```json") {
		t.Errorf("an event with no session keeps its block:\n%s", in.message)
	}
}

func TestASavedTaskCarriesItsParametersUnderItsDescription(t *testing.T) {
	def := &TaskDefinitionText{Description: "Plan the episodes.", Parameters: map[string]any{"count": "1", "follow_up_message": "x", "session": map[string]any{"continue": true}}}
	in, asks, err := composeTaskInput(domain.Trigger{Name: "Weekly", Type: "cron"}, nil, nil, def)
	if err != nil || !asks {
		t.Fatalf("compose: asks=%v err=%v", asks, err)
	}
	if want := "Plan the episodes.\n\nParameters:\n- count: 1"; in.ask != want || in.message != want {
		t.Errorf("ask %q message %q, want %q", in.ask, in.message, want)
	}
}

func TestTheReservedParametersAreTheOnesTheRunsModuleNames(t *testing.T) {
	for _, k := range runsapi.ReservedTaskParameters() {
		if got := domain.DropReserved(map[string]any{k: 1}); len(got) != 0 {
			t.Errorf("%s is reserved by runs and kept by streams", k)
		}
	}
	if got := domain.DropReserved(map[string]any{"a": 1, "b": 2}); len(got) != 2 {
		t.Errorf("streams reserves more than runs names: %v", got)
	}
}

func TestAStreamEventReachesTheAgentWithoutItsCredentials(t *testing.T) {
	body := map[string]any{"event": "invoice.paid", "api_token": "sk_live_1", "author": "ann",
		"lines": []any{map[string]any{"client_secret": "cs_2"}}}
	e := domain.Event{Kind: "webhook", EventKey: "evt_1", ReceivedAt: time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC),
		Data: map[string]any{"body": body}}
	ev := StreamTriggerEvent(e, "Payments", nil)
	tr := domain.Trigger{Name: "Invoices", Type: "stream", TaskParameters: map[string]any{"text": "Book it."}}
	in, _, err := composeTaskInput(tr, ev.Data, &ev, nil)
	if err != nil {
		t.Fatal(err)
	}
	params := buildTaskParameters(tr, ev.Data, "", nil, nil, time.Now())
	carried := scrubCarriedEvent(map[string]any{"body": body})
	for name, got := range map[string]string{"message": in.message, "trigger_data": jsonText(t, params["trigger_data"]), "carried": jsonText(t, carried)} {
		if strings.Contains(got, "sk_live_1") || strings.Contains(got, "cs_2") || !strings.Contains(got, "ann") {
			t.Errorf("%s keeps a credential or lost the author:\n%s", name, got)
		}
	}
	if !strings.Contains(in.message, "- Removed: 2 field(s)") {
		t.Errorf("the message does not say what was removed:\n%s", in.message)
	}
	if body["api_token"] != "sk_live_1" {
		t.Error("the stored event was changed")
	}

	big := map[string]any{"password": "p4ss", "blob": strings.Repeat("x", EventInlineLimitBytes)}
	large := StreamTriggerEvent(domain.Event{Kind: "webhook", Data: map[string]any{"body": big}}, "Payments", nil)
	in, _, err = composeTaskInput(tr, large.Data, &large, nil)
	if err != nil {
		t.Fatal(err)
	}
	if in.eventFile == "" || strings.Contains(jsonText(t, in.eventData), "p4ss") {
		t.Errorf("the input file keeps a credential: file %q", in.eventFile)
	}
}

func jsonText(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestASavedTaskRunsWithItsTriggersParameters(t *testing.T) {
	def := &TaskDefinitionText{Description: "Write the report.", Parameters: map[string]any{"period": "week", "lang": "en"}}
	tr := domain.Trigger{Name: "Monthly", Type: "cron", TaskParameters: map[string]any{"period": "month"}}
	params := buildTaskParameters(tr, nil, "", nil, def, time.Now())
	if params["period"] != "month" || params["lang"] != "en" {
		t.Errorf("the run's parameters are not the task's with the trigger's over them: %v", params)
	}
	ask, err := resolveTaskQuery(tr, nil, def)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ask, "- period: month") || !strings.Contains(ask, "- lang: en") {
		t.Errorf("the ask does not carry the trigger's parameters:\n%s", ask)
	}
}
