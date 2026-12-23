//go:build suite

package runs

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	h "github.com/agentarea/agentarea/agentarea-platform/test/suite/harness"
)

// A saved task made of steps runs them on the real engine in the order their "after" gives; a step
// that fails fails the task, and a retry runs only what is left. What the last step gives is the
// task's result: the task's agent takes no turn.
func TestATaskMadeOfStepsRunsThemAndARetryRunsWhatIsLeft(t *testing.T) { stepsThenARetry(t, true) }

// So does a task that was never saved, its steps written in it.
func TestATaskRunsWithStepsWithoutBeingSaved(t *testing.T) { stepsThenARetry(t, false) }

func stepsThenARetry(t *testing.T, saved bool) {
	w := h.NewWorkspace(t)
	var broken atomic.Bool
	var facts, prices, reviews, joined, leadCalls atomic.Int32
	broken.Store(true)
	host := &fakeHost{reply: func(said string) (string, bool) {
		switch {
		case strings.Contains(said, "STEP-FACTS"):
			facts.Add(1)
			return "RESULT-FACTS", true
		case strings.Contains(said, "STEP-PRICES"):
			prices.Add(1)
			return "RESULT-PRICES", strings.Contains(said, "RESULT-FACTS")
		case strings.Contains(said, "STEP-REVIEWS"):
			reviews.Add(1)
			return "RESULT-REVIEWS", !broken.Load()
		case !strings.Contains(said, "STEP-JOIN"):
			leadCalls.Add(1)
			return "LEAD", true
		}
		joined.Add(1)
		return "JOINED", !strings.Contains(said, "RESULT-FACTS") && strings.Contains(said, "RESULT-PRICES") && strings.Contains(said, "RESULT-REVIEWS")
	}}
	base := host.serve(t)
	cfg := w.Owner.Post(t, w.Path("/provider-configs/"), map[string]any{
		"provider_spec_id": suiteProvider, "name": "Fake", "api_key": "sk-suite", "endpoint_url": base,
	}).Expect(http.StatusOK).Object()
	inst := w.Owner.Post(t, w.Path("/model-instances/"), map[string]any{
		"provider_config_id": cfg["id"], "model_spec_id": suiteChat, "name": "Fake chat",
	}).Expect(http.StatusOK).Object()
	agent := func(name string) string {
		return w.Owner.Post(t, w.Path("/agents/"), map[string]any{
			"name": name, "instruction": "Do the task.", "model_id": inst["id"], "tools": []any{},
		}).Expect(http.StatusOK, http.StatusCreated).Object()["id"].(string)
	}
	worker, lead := agent("Worker"), agent("Lead")
	var taskID string
	if saved {
		save := func(body map[string]any) string {
			return w.Owner.Post(t, w.Path("/task-definitions/"), body).Expect(http.StatusCreated).Object()["id"].(string)
		}
		step := func(ask string) string {
			return save(map[string]any{"name": strings.ToLower(ask), "description": ask, "agent_id": worker})
		}
		factsDef := step("STEP-FACTS")
		def := save(map[string]any{"name": "Report", "description": "Write the report.", "agent_id": lead, "steps": []any{
			map[string]any{"key": "facts", "task_definition_id": factsDef},
			map[string]any{"key": "prices", "task_definition_id": step("STEP-PRICES"), "after": []any{"facts"}},
			map[string]any{"key": "reviews", "agent_id": worker, "description": "STEP-REVIEWS", "after": []any{"facts"}},
			map[string]any{"key": "join", "agent_id": worker, "description": "STEP-JOIN", "after": []any{"prices", "reviews"}},
		}})
		w.Owner.Post(t, w.Path("/task-definitions/"), map[string]any{"name": "Nested", "description": "x", "agent_id": lead,
			"steps": []any{map[string]any{"key": "a", "task_definition_id": def}}}).Expect(http.StatusBadRequest)
		w.Owner.Delete(t, w.Path("/task-definitions/"+factsDef)).Expect(http.StatusConflict)
		taskID = w.Owner.Post(t, w.Path("/task-definitions/"+def+"/run"), map[string]any{}).Expect(http.StatusCreated).Object()["id"].(string)
	} else {
		step := func(key, ask string, after ...any) map[string]any {
			return map[string]any{"key": key, "agent_id": worker, "description": ask, "after": append([]any{}, after...)}
		}
		start := func(steps ...any) *h.Response {
			return w.Owner.Post(t, w.Path("/agents/"+lead+"/tasks/sync"), map[string]any{"description": "Write the report.", "steps": steps})
		}
		start(step("a", "x", "ghost")).Expect(http.StatusBadRequest)
		start(map[string]any{"key": "a", "after": 1}).Expect(http.StatusUnprocessableEntity)
		taskID = start(step("facts", "STEP-FACTS"), step("prices", "STEP-PRICES", "facts"), step("reviews", "STEP-REVIEWS", "facts"), step("join", "STEP-JOIN", "prices", "reviews")).
			Expect(http.StatusOK, http.StatusCreated).Object()["id"].(string)
	}
	path := w.Path("/agents/" + lead + "/tasks/" + taskID)
	reach := func(want string) map[string]any {
		var got map[string]any
		h.Eventually(t, 90*time.Second, func() error {
			got = w.Owner.Get(t, path).Expect(http.StatusOK).Object()
			if got["status"] != want {
				return fmt.Errorf("status %v (%v), want %s", got["status"], got["error"], want)
			}
			return nil
		})
		return got
	}
	failed := reach("failed")
	if msg := fmt.Sprint(failed["error"]); !strings.Contains(msg, "Step 'reviews' did not finish") || failed["failure_reason"] != "step_failed" {
		t.Fatalf("failed task %v", failed)
	}
	if joined.Load() != 0 || facts.Load() == 0 || prices.Load() == 0 {
		t.Fatalf("calls: facts %d, prices %d, the last step %d", facts.Load(), prices.Load(), joined.Load())
	}

	factsBefore, pricesBefore := facts.Load(), prices.Load()
	broken.Store(false)
	h.Eventually(t, 30*time.Second, func() error {
		if r := w.Owner.Post(t, path+"/retry", nil); r.Status != http.StatusOK {
			return fmt.Errorf("retry answered %d", r.Status)
		}
		return nil
	})
	done := reach("completed")
	if res, _ := done["result"].(map[string]any); res == nil || res["response"] != "JOINED" {
		t.Fatalf("result %v", done["result"])
	}
	if n := leadCalls.Load(); n != 0 {
		t.Fatalf("the task's agent was called %d times", n)
	}
	if facts.Load() != factsBefore || prices.Load() != pricesBefore {
		t.Fatalf("the retry ran finished steps again: facts %d->%d, prices %d->%d", factsBefore, facts.Load(), pricesBefore, prices.Load())
	}
}
