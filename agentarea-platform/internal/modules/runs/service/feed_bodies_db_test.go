package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

type feedJSON struct {
	Events []struct {
		EventType string         `json:"event_type"`
		Metadata  map[string]any `json:"metadata"`
	} `json:"events"`
}

func feedPage(t *testing.T, s *Surface, p Principal, taskID string, revealed bool) map[string]map[string]any {
	t.Helper()
	ws, err := scope.NewWorkspace(p.WorkspaceID, "")
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.eventsPage(context.Background(), ws, Task{ID: taskID, AgentID: p.AgentID}, 1, 50, nil,
		func() (bool, error) { return revealed, nil })
	if err != nil {
		t.Fatal(err)
	}
	raw, err := wirejson.Marshal(page, wirejson.Compact)
	if err != nil {
		t.Fatal(err)
	}
	var got feedJSON
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, e := range got.Events {
		out[e.EventType] = e.Metadata
	}
	return out
}

// A body kept outside its row reads like any other: the feed, a page or live,
// shows a tool's output to the task's viewer and a person's message to all.
func TestTheFeedReadsBodiesStoredOutsideTheirRows(t *testing.T) {
	d := openDB(t)
	p, taskID := seed(t, d)
	b := newMemBlob()
	output := strings.Repeat("row\n", domain.BodyOffloadBytes/4+10)
	message := strings.Repeat("m", domain.BodyOffloadBytes+10)
	w := New(Deps{DB: d, Blob: b, Events: &fakeEvents{}, Audit: &fakeAudit{}, Pricing: eurPricing{}, Log: quiet()})
	if _, err := w.Record(context.Background(), p, RecordInput{TaskID: taskID, ExecutionID: "e1", Rows: []domain.Entry{
		{Seq: 0, EventID: uuid.NewString(), Kind: domain.KindMessage, Role: "user", Content: message},
		{Seq: 1, EventID: uuid.NewString(), Kind: domain.KindMessage, Role: "tool", ToolCallID: "c1", Content: output},
		{Seq: 2, EventID: uuid.NewString(), Kind: domain.KindEvent, Name: domain.EventToolResult, Meta: map[string]any{
			"task_id": taskID, "tool_name": "activate_skill", "tool_call_id": "c1", "success": true,
		}},
	}}); err != nil {
		t.Fatal(err)
	}
	if len(b.m) != 2 {
		t.Fatalf("%d bodies outside their rows, want 2", len(b.m))
	}
	s := NewSurface(SurfaceDeps{DB: d, Blob: b, Log: quiet(), Now: fixedNow})

	shown := feedPage(t, s, p, taskID, true)
	if got := shown[domain.EventToolResult]["result"]; got != output {
		t.Fatalf("result has %d chars, want %d", len(fmt.Sprint(got)), len(output))
	}
	hidden := feedPage(t, s, p, taskID, false)
	if _, has := hidden[domain.EventToolResult]["result"]; has {
		t.Fatal("a viewer without the task reads the output")
	}
	for _, page := range []map[string]map[string]any{shown, hidden} {
		if page[domain.EventMessageReceived]["content"] != message {
			t.Fatal("the person's message is not whole")
		}
		if _, has := page[domain.EventMessageReceived]["content_stored_separately"]; has {
			t.Fatal("a message that was read is still marked stored separately")
		}
	}

	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	c := authn.Caller{Workspace: ws}
	id := uuid.MustParse(taskID)
	envs, _, err := s.snapshotBatch(context.Background(), c, id, -1, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(envs) != 2 {
		t.Fatalf("%d envelopes", len(envs))
	}
	if v, _ := envs[1].Data.Get("result"); v != output {
		t.Fatal("the stream's snapshot lost the output")
	}
	live, err := s.reread(context.Background(), c, id, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := live.Data.Get("content"); v != message {
		t.Fatal("a live message kept outside its row is not read back")
	}
}

// A body whose object is gone leaves the rest of the task readable.
func TestTheFeedOutlivesALostBody(t *testing.T) {
	d := openDB(t)
	p, taskID := seed(t, d)
	b := newMemBlob()
	w := New(Deps{DB: d, Blob: b, Events: &fakeEvents{}, Audit: &fakeAudit{}, Pricing: eurPricing{}, Log: quiet()})
	if _, err := w.Record(context.Background(), p, RecordInput{TaskID: taskID, ExecutionID: "e1", Rows: []domain.Entry{
		{Seq: 0, EventID: uuid.NewString(), Kind: domain.KindMessage, Role: "user", Content: strings.Repeat("m", domain.BodyOffloadBytes+1)},
	}}); err != nil {
		t.Fatal(err)
	}
	clear(b.m)
	page := feedPage(t, NewSurface(SurfaceDeps{DB: d, Blob: b, Log: quiet(), Now: fixedNow}), p, taskID, true)
	if page[domain.EventMessageReceived]["content_stored_separately"] != true {
		t.Fatalf("message %v", page[domain.EventMessageReceived])
	}
}
