//go:build suite

package runs

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	h "github.com/agentarea/agentarea/agentarea-platform/test/suite/harness"
)

// shopHost is an OpenAI-compatible provider whose first turn runs a script, and the shop
// API the script calls: 5 pages of 40 orders, and a refund nobody should reach.
type shopHost struct {
	mu       sync.Mutex
	requests []map[string]any
	pages    int
	refunds  int
	script   string
}

func (f *shopHost) serve(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/orders":
			f.pages++
			var page int
			_, _ = fmt.Sscan(r.URL.Query().Get("page"), &page)
			orders := make([]map[string]any, 40)
			for i := range orders {
				orders[i] = map[string]any{"id": page*100 + i, "total": i, "note": strings.Repeat("n", 200)}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"orders": orders, "more": page < 5})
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
		msg, finish := map[string]any{"role": "assistant", "content": finalAnswer}, "stop"
		if !hasToolResult(req) {
			args, _ := json.Marshal(map[string]any{"code": f.script})
			msg, finish = map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{map[string]any{
				"index": 0, "id": "call_suite_1", "type": "function", "function": map[string]any{"name": "code", "arguments": string(args)},
			}}}, "tool_calls"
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

func shopAPI() map[string]any {
	ok := map[string]any{"200": map[string]any{"description": "ok"}}
	return map[string]any{
		"openapi": "3.0.0", "info": map[string]any{"title": "Shop", "version": "1.0.0"},
		"paths": map[string]any{
			"/orders": map[string]any{"get": map[string]any{"operationId": "listOrders", "summary": "List orders by page", "responses": ok,
				"parameters": []any{map[string]any{"name": "page", "in": "query", "required": true, "schema": map[string]any{"type": "integer"}}}}},
			"/refunds": map[string]any{"post": map[string]any{"operationId": "refund", "summary": "Refund an order", "responses": ok}},
		},
	}
}

// A script pages through an API in one model turn: the model reads its result, not the
// orders; each call is an event of the task; and policy refuses the script a call as it
// would refuse the model.
func TestAnAgentCallsItsConnectionFromCode(t *testing.T) {
	w := h.NewWorkspace(t)
	host := &shopHost{script: `
		interface Order { id: number; total: number }
		const orders: Order[] = [];
		for (let page = 1; ; page++) {
			const r = await tools.shop.listOrders({ page });
			orders.push(...r.orders);
			if (!r.more) break;
		}
		let refused = "";
		try { await (tools.shop as any).refund({}); } catch (e) { refused = e.message; }
		return { orders: orders.length, total: orders.reduce((n, o) => n + o.total, 0), refused };`}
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
		"tools": []any{map[string]any{"type": "code", "name": "agentarea/code"}, map[string]any{"type": "connection", "name": conn["id"]}},
	}).Expect(http.StatusOK, http.StatusCreated).Object()["id"].(string)

	tasks := "/agents/" + agent + "/tasks/"
	task := w.Owner.Post(t, w.Path(tasks+"sync"), map[string]any{
		"description": "How many orders are there?",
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
	if len(host.requests) != 2 || host.pages != 5 || host.refunds != 0 {
		t.Fatalf("%d model calls, %d pages, %d refunds; want 2, 5, 0", len(host.requests), host.pages, host.refunds)
	}
	if offered := toolNames(host.requests[0]); strings.Contains(strings.Join(offered, " "), "listOrders") {
		t.Fatalf("the connection's operations are still the model's tools: %v", offered)
	}
	tools, _ := json.Marshal(host.requests[0]["tools"])
	if !strings.Contains(string(tools), "listOrders(args: { page: number })") || strings.Contains(string(tools), "refund(") {
		t.Fatalf("the catalog: %s", tools)
	}
	said, _ := json.Marshal(host.requests[1]["messages"])
	if !strings.Contains(string(said), `\"orders\":200,\"total\":3900`) || strings.Contains(string(said), "nnnnnnnn") {
		t.Fatalf("the model read %s", said)
	}
	page, _ := w.Owner.Get(t, w.Path(tasks+taskID+"/events")).Expect(http.StatusOK).JSON().(map[string]any)
	events, _ := page["events"].([]any)
	nested := 0
	for _, e := range events {
		ev, _ := e.(map[string]any)
		data, _ := ev["data"].(map[string]any)
		if ev["event_type"] == "tool.result" && data["parent_tool_call_id"] == "call_suite_1" {
			nested++
			if data["success"] != true || !strings.Contains(fmt.Sprint(data["result"]), `"orders"`) {
				t.Fatalf("a call of the script: %v", data)
			}
		}
	}
	if nested != 5 {
		t.Fatalf("%d of the script's calls are in the log, want 5", nested)
	}
}
