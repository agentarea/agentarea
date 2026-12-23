//go:build suite

package runs

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	h "github.com/agentarea/agentarea/agentarea-platform/test/suite/harness"
)

// A connection is given to a task, narrowed to one operation, the same way whatever the task is: one
// started now, a saved one, or a step of another. Its agent has no connection of its own.
func TestEveryTaskTakesItsConnectionsTheSameWay(t *testing.T) {
	w := h.NewWorkspace(t)
	host := &fakeHost{}
	base := host.serve(t)
	cfg := w.Owner.Post(t, w.Path("/provider-configs/"), map[string]any{
		"provider_spec_id": suiteProvider, "name": "Fake", "api_key": "sk-suite", "endpoint_url": base,
	}).Expect(http.StatusOK).Object()
	inst := w.Owner.Post(t, w.Path("/model-instances/"), map[string]any{
		"provider_config_id": cfg["id"], "model_spec_id": suiteChat, "name": "Fake chat",
	}).Expect(http.StatusOK).Object()
	spec := answerAPI()
	spec["paths"].(map[string]any)["/api/answer"].(map[string]any)["delete"] = map[string]any{
		"operationId": "deleteAnswer", "summary": "Delete the suite answer", "responses": map[string]any{"200": map[string]any{"description": "ok"}},
	}
	conn := w.Owner.Post(t, w.Path("/connections/"), map[string]any{
		"kind": "openapi", "name": "Answers", "openapi": map[string]any{"base_url": base, "spec_content": spec},
	}).Expect(http.StatusCreated).Object()["id"]
	agent := w.Owner.Post(t, w.Path("/agents/"), map[string]any{"name": "Bare", "instruction": "Answer the question.", "model_id": inst["id"], "tools": []any{}}).
		Expect(http.StatusOK, http.StatusCreated).Object()["id"].(string)
	with := func(tools ...any) map[string]any {
		return map[string]any{"connections": []any{map[string]any{"id": conn, "allowed_tools": append([]any{}, tools...)}}}
	}
	sync := func(body map[string]any) *h.Response {
		return w.Owner.Post(t, w.Path("/agents/"+agent+"/tasks/sync"), body)
	}
	save := func(parameters map[string]any) *h.Response {
		return w.Owner.Post(t, w.Path("/task-definitions/"), map[string]any{"name": "Ask", "description": "What is the answer?", "agent_id": agent, "parameters": parameters})
	}
	sync(map[string]any{"description": "x", "parameters": with()}).Expect(http.StatusUnprocessableEntity)
	save(with()).Expect(http.StatusUnprocessableEntity)
	saved := save(with("getAnswer")).Expect(http.StatusCreated).Object()["id"].(string)

	end := func(id string) map[string]any {
		var got map[string]any
		h.Eventually(t, 45*time.Second, func() error {
			got = w.Owner.Get(t, w.Path("/agents/"+agent+"/tasks/"+id)).Expect(http.StatusOK).Object()
			if got["status"] != "completed" && got["status"] != "failed" {
				return fmt.Errorf("status %v", got["status"])
			}
			return nil
		})
		return got
	}
	steps := func(step map[string]any) map[string]any {
		step["key"] = "ask"
		return map[string]any{"description": "Find out.", "steps": []any{step}}
	}
	for name, start := range map[string]func() *h.Response{
		"a task": func() *h.Response {
			return sync(map[string]any{"description": "What is the answer?", "parameters": with("getAnswer")})
		},
		"a saved task": func() *h.Response {
			return w.Owner.Post(t, w.Path("/task-definitions/"+saved+"/run"), map[string]any{})
		},
		"a step": func() *h.Response {
			return sync(steps(map[string]any{"agent_id": agent, "description": "What is the answer?", "parameters": with("getAnswer")}))
		},
		"a saved task as step": func() *h.Response { return sync(steps(map[string]any{"task_definition_id": saved})) },
	} {
		host.mu.Lock()
		host.requests, host.apiCalls = nil, 0
		host.mu.Unlock()
		got := end(start().Expect(http.StatusOK, http.StatusCreated).Object()["id"].(string))
		_, calls, offered := host.seen()
		if got["status"] != "completed" || calls != 1 || !slices.Contains(offered, "getAnswer") || slices.Contains(offered, "deleteAnswer") {
			t.Errorf("%s: %v (%v), the API was called %d times, offered %v", name, got["status"], got["error"], calls, offered)
		}
	}
	id := sync(map[string]any{"description": "x", "parameters": with("noSuchThing")}).Expect(http.StatusOK, http.StatusCreated).Object()["id"].(string)
	if got := end(id); got["status"] != "failed" {
		t.Errorf("a task given an operation that does not exist: %v", got["status"])
	}
}
