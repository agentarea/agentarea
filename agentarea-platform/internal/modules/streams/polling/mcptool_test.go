package polling

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type toolAnswers struct {
	answers []MCPToolAnswer
	calls   []MCPToolCall
}

func (t *toolAnswers) CallTool(_ context.Context, call MCPToolCall) (MCPToolAnswer, error) {
	t.calls = append(t.calls, call)
	a := t.answers[0]
	t.answers = t.answers[1:]
	return a, nil
}

func history(ids ...int) MCPToolAnswer {
	var results []map[string]any
	for _, id := range ids {
		results = append(results, map[string]any{"id": id, "text": "post"})
	}
	raw, _ := json.Marshal(map[string]any{"results": results})
	return MCPToolAnswer{Structured: map[string]any{"result": string(raw)}, Text: string(raw)}
}

func toolFetch(cursor string) Fetch {
	return Fetch{
		SourceID: "s1", MCPInstanceID: "i1", WorkspaceID: "w1", CreatedBy: "u1",
		Values: Values{Cursor: cursor, Config: map[string]any{
			"tool": "get_history", "arguments": `{"chat_id":"durov","limit":20}`, "items": "results",
		}},
	}
}

func keys(t *testing.T, r Result) []string {
	t.Helper()
	var out []string
	for _, it := range r.Items {
		out = append(out, it.(map[string]any)["key"].(string))
	}
	return out
}

func TestMCPToolFirstPollRecordsThenYieldsNewItemsOldestFirst(t *testing.T) {
	tools := &toolAnswers{answers: []MCPToolAnswer{history(580, 579), history(582, 581, 580, 579)}}
	tr := &MCPToolTransport{caller: tools}

	first, err := tr.Fetch(context.Background(), toolFetch(""))
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 0 || first.Cursor == "" {
		t.Fatalf("first poll = %d items, cursor %q; want none and a cursor", len(first.Items), first.Cursor)
	}
	second, err := tr.Fetch(context.Background(), toolFetch(first.Cursor))
	if err != nil {
		t.Fatal(err)
	}
	got := keys(t, second)
	if len(got) != 2 || !strings.HasSuffix(got[0], ":581") || !strings.HasSuffix(got[1], ":582") {
		t.Fatalf("keys = %v; want 581 then 582", got)
	}
	item := second.Items[0].(map[string]any)
	if item["id"] != "581" || item["item"].(map[string]any)["text"] != "post" {
		t.Fatalf("item = %v", item)
	}
	c := tools.calls[0]
	if c.WorkspaceID != "w1" || c.UserID != "u1" || c.InstanceID != "i1" || c.Tool != "get_history" || c.Arguments["chat_id"] != "durov" {
		t.Fatalf("call = %+v", c)
	}
}

func TestMCPToolKeysDifferByArguments(t *testing.T) {
	a, err := ToolItems(history(7), MCPToolConfig{Tool: "get_history", Arguments: map[string]any{"chat_id": "a"}, Items: "results", ID: "id"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := ToolItems(history(7), MCPToolConfig{Tool: "get_history", Arguments: map[string]any{"chat_id": "b"}, Items: "results", ID: "id"})
	if err != nil {
		t.Fatal(err)
	}
	if a[0]["key"] == b[0]["key"] {
		t.Fatalf("post 7 of two chats shares key %v", a[0]["key"])
	}
}

func TestMCPToolReadsTextWhenStructuredContentIsDropped(t *testing.T) {
	answer := history(1)
	answer.Structured = nil
	items, err := ToolItems(answer, MCPToolConfig{Tool: "t", Items: "results", ID: "id"})
	if err != nil || len(items) != 1 || items[0]["id"] != "1" {
		t.Fatalf("items = %v, err = %v", items, err)
	}
}

func TestMCPToolRefusesWhatIsNotAFeed(t *testing.T) {
	cfg := MCPToolConfig{Tool: "t", Items: "results", ID: "id"}
	for name, answer := range map[string]MCPToolAnswer{
		"prose":      {Text: "no posts today"},
		"no list":    {Structured: map[string]any{"results": "x", "more": 1}},
		"no id":      {Structured: map[string]any{"results": []any{map[string]any{"text": "x"}}, "more": 1}},
		"not object": {Structured: map[string]any{"results": []any{"x"}, "more": 1}},
		"empty":      {},
	} {
		if _, err := ToolItems(answer, cfg); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestMCPToolFailedCallIsAnError(t *testing.T) {
	tr := &MCPToolTransport{caller: &toolAnswers{answers: []MCPToolAnswer{{Failed: "flood wait"}}}}
	if _, err := tr.Fetch(context.Background(), toolFetch("")); err == nil || !strings.Contains(err.Error(), "flood wait") {
		t.Fatalf("err = %v", err)
	}
}
