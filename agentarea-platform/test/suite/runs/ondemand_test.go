//go:build suite

package runs

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	h "github.com/agentarea/agentarea/agentarea-platform/test/suite/harness"
)

// shopHost is an OpenAI-compatible provider that loads, then calls, the operation it wants,
// and the shop API behind the connection.
type shopHost struct {
	mu       sync.Mutex
	requests []map[string]any
	orders   []string
	refunds  int
}

func (f *shopHost) serve(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/orders":
			f.orders = append(f.orders, r.URL.Query().Get("page"))
			_, _ = w.Write([]byte(`{"orders":[{"id":4711}]}`))
			return
		case "/refunds":
			f.refunds++
			_, _ = w.Write([]byte(`{}`))
			return
		}
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.Error(w, "not a chat completion", http.StatusBadRequest)
			return
		}
		f.requests = append(f.requests, req)
		call := func(id, name, args string) map[string]any {
			return map[string]any{"index": 0, "id": id, "type": "function", "function": map[string]any{"name": name, "arguments": args}}
		}
		second := call("call_suite_3", "call_tool", `{"tool_name":"refund","arguments":{}}`)
		second["index"] = 1
		msg, finish := map[string]any{"role": "assistant", "content": finalAnswer}, "stop"
		switch len(f.requests) {
		case 1:
			msg, finish = map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{call("call_suite_1", "load_tools", `{"tool_names":["listOrders"]}`)}}, "tool_calls"
		case 2:
			msg, finish = map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{
				call("call_suite_2", "call_tool", `{"tool_name":"listOrders","arguments":{"page":3}}`), second}}, "tool_calls"
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, chunk := range []map[string]any{
			{"id": "c", "object": "chat.completion.chunk", "choices": []any{map[string]any{"index": 0, "delta": msg}}},
			{"id": "c", "object": "chat.completion.chunk", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": finish}}},
			{"id": "c", "object": "chat.completion.chunk", "choices": []any{}, "usage": map[string]any{"prompt_tokens": 20, "completion_tokens": 5, "total_tokens": 25}},
		} {
			b, _ := json.Marshal(chunk)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return h.StackURL(srv.URL)
}

// shopAPI is heavier than the tool list every model call may carry.
func shopAPI() map[string]any {
	ok := map[string]any{"200": map[string]any{"description": "ok"}}
	page := []any{map[string]any{"name": "page", "in": "query", "required": true, "schema": map[string]any{"type": "integer"}}}
	paths := map[string]any{
		"/orders":  map[string]any{"get": map[string]any{"operationId": "listOrders", "summary": "List orders by page", "responses": ok, "parameters": page}},
		"/refunds": map[string]any{"post": map[string]any{"operationId": "refund", "summary": "Refund an order", "responses": ok}},
	}
	for i := range 60 {
		paths[fmt.Sprintf("/reports/%d", i)] = map[string]any{"get": map[string]any{"operationId": fmt.Sprintf("report%d", i),
			"summary": strings.Repeat("Read a report and what it has. ", 30), "responses": ok}}
	}
	return map[string]any{"openapi": "3.0.0", "info": map[string]any{"title": "Shop", "version": "1.0.0"}, "paths": paths}
}

// The operations of a heavy connection stay out of the model's list, which never changes;
// the model loads one, calls it, and is logged as having called it; one policy denies is
// neither named nor called.
func TestAHeavyConnectionIsReachedOnDemand(t *testing.T) {
	w := h.NewWorkspace(t)
	host := &shopHost{}
	base := host.serve(t)
	cfg := w.Owner.Post(t, w.Path("/provider-configs/"), map[string]any{
		"provider_spec_id": suiteProvider, "name": "Fake", "api_key": "sk-suite", "endpoint_url": base,
	}).Expect(http.StatusOK).Object()
	inst := w.Owner.Post(t, w.Path("/model-instances/"), map[string]any{
		"provider_config_id": cfg["id"], "model_spec_id": suiteChat, "name": "Fake chat",
	}).Expect(http.StatusOK).Object()
	conn := w.Owner.Post(t, w.Path("/connections/"), map[string]any{
		"kind": "openapi", "name": "Shop", "openapi": map[string]any{"base_url": base, "spec_content": shopAPI()},
	}).Expect(http.StatusCreated).Object()
	agent := w.Owner.Post(t, w.Path("/agents/"), map[string]any{
		"name": "Analyst", "instruction": "Answer the question.", "model_id": inst["id"],
		"tools": []any{map[string]any{"type": "connection", "name": conn["id"]}},
	}).Expect(http.StatusOK, http.StatusCreated).Object()["id"].(string)

	tasks := "/agents/" + agent + "/tasks/"
	task := w.Owner.Post(t, w.Path(tasks+"sync"), map[string]any{
		"description": "What is on page 3 of the orders?",
		"task_policy": map[string]any{
			"budget":    map[string]any{"run_budget_usd": "1.00"},
			"tokens":    map[string]any{"max_tokens": 10000, "max_tokens_per_call": 1000},
			"execution": map[string]any{"max_model_turns": 5, "max_tool_calls_per_turn": 2, "max_tool_calls_total": 20},
			"tools":     map[string]any{"denied": []any{"conn:" + fmt.Sprint(conn["id"]) + ":refund"}},
		},
	}).Expect(http.StatusOK).Object()
	taskID, _ := task["id"].(string)
	h.Eventually(t, 90*time.Second, func() error {
		final := w.Owner.Get(t, w.Path(tasks+taskID)).Expect(http.StatusOK).Object()
		switch final["status"] {
		case "completed":
			return nil
		case "failed", "cancelled", "canceled":
			t.Fatalf("task ended %v: %v", final["status"], final)
		}
		return fmt.Errorf("status %v", final["status"])
	})

	host.mu.Lock()
	defer host.mu.Unlock()
	if len(host.requests) != 3 || !reflect.DeepEqual(host.orders, []string{"3"}) || host.refunds != 0 {
		said, _ := json.Marshal(host.requests[len(host.requests)-1]["messages"])
		t.Fatalf("%d model calls, orders %v, %d refunds; want 3, [3], 0; the model read %s", len(host.requests), host.orders, host.refunds, said)
	}
	for _, r := range host.requests[1:] {
		if !reflect.DeepEqual(r["tools"], host.requests[0]["tools"]) {
			t.Fatal("the model's tool list changed within the run")
		}
	}
	if offered := strings.Join(toolNames(host.requests[0]), " "); strings.Contains(offered, "report1") || !strings.Contains(offered, "call_tool") {
		t.Fatalf("offered %s", offered)
	}
	prompt, _ := json.Marshal(host.requests[0]["messages"])
	if !strings.Contains(string(prompt), "- listOrders: List orders by page") || strings.Contains(string(prompt), "- refund") {
		t.Fatalf("the prompt: %s", prompt)
	}
	said, _ := json.Marshal(host.requests[2]["messages"])
	if !strings.Contains(string(said), `\"required\":[\"page\"]`) || !strings.Contains(string(said), "4711") || strings.Contains(string(said), `"name":"listOrders"`) {
		t.Fatalf("the model read %s", said)
	}
	page, _ := w.Owner.Get(t, w.Path(tasks+taskID+"/events")).Expect(http.StatusOK).JSON().(map[string]any)
	events, _ := page["events"].([]any)
	logged := false
	for _, e := range events {
		ev, _ := e.(map[string]any)
		data, _ := ev["data"].(map[string]any)
		if ev["event_type"] == "tool.result" && data["tool_call_id"] == "call_suite_2" {
			args, _ := json.Marshal(data["arguments"])
			logged = data["tool_name"] == "listOrders" && data["success"] == true && string(args) == `{"page":3}`
			if !logged {
				t.Fatalf("the log has %v", data)
			}
		}
	}
	if !logged {
		t.Fatal("the log does not have the call of listOrders")
	}
}
