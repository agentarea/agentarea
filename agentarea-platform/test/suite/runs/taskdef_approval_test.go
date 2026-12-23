//go:build suite

package runs

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	h "github.com/agentarea/agentarea/agentarea-platform/test/suite/harness"
)

// taskHost is a model that runs the saved task it is offered as a tool, once, and answers "WROTE"
// to whoever is asked to WRITE. asked holds what the writer read last.
type taskHost struct{ asked atomic.Value }

func (f *taskHost) serve(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "not a chat completion", http.StatusBadRequest)
			return
		}
		said, _ := json.Marshal(req["messages"])
		msg, finish := map[string]any{"role": "assistant", "content": "LED"}, "stop"
		tool := ""
		for _, n := range toolNames(req) {
			if strings.HasPrefix(n, "run_task_") {
				tool = n
			}
		}
		switch {
		case tool != "" && !hasToolResult(req):
			msg = map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{map[string]any{
				"index": 0, "id": "call_suite_1", "type": "function", "function": map[string]any{"name": tool, "arguments": `{"message": "ABOUT-PRICES"}`}}}}
			finish = "tool_calls"
		case tool == "" && strings.Contains(string(said), "WRITE"):
			f.asked.Store(string(said))
			msg["content"] = "WROTE"
		}
		usage := map[string]any{"prompt_tokens": 20, "completion_tokens": 5, "total_tokens": 25}
		if stream, _ := req["stream"].(bool); !stream {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "chatcmpl-suite", "object": "chat.completion", "model": req["model"],
				"choices": []any{map[string]any{"index": 0, "message": msg, "finish_reason": finish}}, "usage": usage})
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, chunk := range []map[string]any{
			{"id": "chatcmpl-suite", "object": "chat.completion.chunk", "choices": []any{map[string]any{"index": 0, "delta": msg}}},
			{"id": "chatcmpl-suite", "object": "chat.completion.chunk", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": finish}}},
			{"id": "chatcmpl-suite", "object": "chat.completion.chunk", "choices": []any{}, "usage": usage},
		} {
			b, _ := json.Marshal(chunk)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return h.StackURL(srv.URL)
}

// One rule on a saved task holds it for a person both as a step of a task and as another agent's
// tool, and what the person adds when approving a step reaches it.
func TestARuleOnASavedTaskHoldsItAsAStepAndAsATool(t *testing.T) {
	w := h.NewWorkspace(t)
	host := &taskHost{}
	cfg := w.Owner.Post(t, w.Path("/provider-configs/"), map[string]any{
		"provider_spec_id": suiteProvider, "name": "Fake", "api_key": "sk-suite", "endpoint_url": host.serve(t),
	}).Expect(http.StatusOK).Object()
	inst := w.Owner.Post(t, w.Path("/model-instances/"), map[string]any{
		"provider_config_id": cfg["id"], "model_spec_id": suiteChat, "name": "Fake chat",
	}).Expect(http.StatusOK).Object()
	agent := func(name string, tools ...any) string {
		return w.Owner.Post(t, w.Path("/agents/"), map[string]any{"name": name, "instruction": "Do the task.", "model_id": inst["id"],
			"tools": append([]any{}, tools...)}).Expect(http.StatusOK, http.StatusCreated).Object()["id"].(string)
	}
	writer := agent("Writer")
	draft := w.Owner.Post(t, w.Path("/task-definitions/"), map[string]any{"name": "Draft", "description": "WRITE", "agent_id": writer}).
		Expect(http.StatusCreated).Object()["id"].(string)
	lead := agent("Lead", map[string]any{"type": "task", "name": "Draft", "settings": map[string]any{"task_definition_id": draft}})
	w.Owner.Delete(t, w.Path("/task-definitions/"+draft)).Expect(http.StatusConflict)
	w.Owner.Post(t, w.Path("/policies"), map[string]any{"subject_type": "workspace", "subject_id": w.ID, "target": "tool:task:" + draft,
		"effect": "approval", "params": map[string]any{}}).Expect(http.StatusOK, http.StatusCreated)

	run := func(by string, body map[string]any, comment string) (shown map[string]any, result string) {
		t.Helper()
		id := w.Owner.Post(t, w.Path("/agents/"+by+"/tasks/sync"), body).Expect(http.StatusOK, http.StatusCreated).Object()["id"].(string)
		path := w.Path("/agents/" + by + "/tasks/" + id)
		reach := func(want string) (got map[string]any) {
			h.Eventually(t, 60*time.Second, func() error {
				if got = w.Owner.Get(t, path).Expect(http.StatusOK).Object(); got["status"] != want {
					return fmt.Errorf("status %v (%v), want %s", got["status"], got["error"], want)
				}
				return nil
			})
			return got
		}
		host.asked.Store("")
		reach("waiting_for_approval")
		if asked := host.asked.Load(); asked != "" {
			t.Fatalf("the saved task ran before the decision: %v", asked)
		}
		var pending []map[string]any
		raw, _ := json.Marshal(w.Owner.Get(t, path+"/escalations").Expect(http.StatusOK).JSON())
		if err := json.Unmarshal(raw, &pending); err != nil || len(pending) != 1 {
			t.Fatalf("escalations = %s %v", raw, err)
		}
		w.Owner.Post(t, path+"/resolve-escalation", map[string]any{"escalation_id": pending[0]["escalation_id"], "approved": true, "comment": comment}).
			Expect(http.StatusOK)
		res, _ := reach("completed")["result"].(map[string]any)
		shown, _ = pending[0]["tool_args"].(map[string]any)
		return shown, fmt.Sprint(res["response"])
	}

	shown, got := run(writer, map[string]any{"description": "A post.", "parameters": map[string]any{"trigger_type": "cron"},
		"steps": []any{map[string]any{"key": "draft", "task_definition_id": draft}}}, "KEEP-IT-SHORT")
	if got != "WROTE" || shown["step"] != "Draft" || !strings.Contains(fmt.Sprint(host.asked.Load()), "KEEP-IT-SHORT") {
		t.Fatalf("as a step: result %q, shown %v, asked %v", got, shown, host.asked.Load())
	}
	shown, got = run(lead, map[string]any{"description": "Publish a post."}, "")
	if got != "LED" || shown["message"] != "ABOUT-PRICES" || !strings.Contains(fmt.Sprint(host.asked.Load()), "ABOUT-PRICES") {
		t.Fatalf("as a tool: result %q, shown %v, asked %v", got, shown, host.asked.Load())
	}
}
