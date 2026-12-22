package workflows

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// skillOutage answers activate_skill_activity with ServiceUnreachable until up() is true.
type skillOutage struct {
	mu    sync.Mutex
	calls int
	up    func(calls int) bool
}

func (s *skillOutage) activate(_ context.Context, _ ActivateSkillRequest) (ActivateSkillResult, error) {
	s.mu.Lock()
	s.calls++
	n := s.calls
	s.mu.Unlock()
	if !s.up(n) {
		return ActivateSkillResult{}, temporal.NewApplicationError("blob store is unreachable", "ServiceUnreachable", map[string]any{"service": "Blob store"})
	}
	return ActivateSkillResult{Chars: 120, EstTokens: 30}, nil
}

func skillRun(t *testing.T, wait api.OutageWait, up func(int) bool) (*fakeRun, *skillOutage, func() error) {
	t.Helper()
	f := newFakeRun()
	f.cfg.Skills = []api.Skill{{ID: "skill-1", Name: "pdf", Description: "PDF work"}}
	f.cfg.OutageWait = wait
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "c1", Name: domain.ToolActivateSkill, Arguments: `{"skill_name": "pdf"}`}),
		text("Done with the skill."),
	)
	s := &skillOutage{up: up}
	env := newEnv(t, f)
	env.RegisterActivityWithOptions(s.activate, activity.RegisterOptions{Name: api.ActivityActivateSkill})
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	return f, s, env.GetWorkflowError
}

func statusesOf(f *fakeRun, task string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, s := range f.statuses[task] {
		out = append(out, s.Status)
	}
	return out
}

func TestSkillActivationWaitsOutAnOutageAndGoesOn(t *testing.T) {
	wait := api.OutageWait{RetryWindow: time.Minute, Backoff: []time.Duration{time.Minute, 5 * time.Minute}, Deadline: time.Hour}
	var recoveredAt int
	f, s, werr := skillRun(t, wait, func(n int) bool {
		if recoveredAt == 0 && n >= 9 {
			recoveredAt = n
		}
		return recoveredAt != 0
	})
	if err := werr(); err != nil {
		t.Fatalf("workflow failed: %v", err)
	}
	contains(t, f.events(parentTask), domain.EventTaskAwaitingInfra, domain.EventTaskInfraRecovered, domain.EventToolResult)
	awaiting := f.eventData(parentTask, domain.EventTaskAwaitingInfra)
	if awaiting[0]["service"] != "Blob store" || awaiting[0]["retry_in_seconds"] != float64(60) && awaiting[0]["retry_in_seconds"] != int64(60) {
		t.Fatalf("awaiting = %+v", awaiting[0])
	}
	contains(t, statusesOf(f, parentTask), StatusWaitingForInfra, "running", StatusCompleted)
	results := f.eventData(parentTask, domain.EventToolResult)
	if len(results) == 0 || results[0]["success"] != true {
		t.Fatalf("skill result = %+v (calls %d)", results, s.calls)
	}
}

func TestSkillActivationGivesUpAtTheDeadline(t *testing.T) {
	wait := api.OutageWait{RetryWindow: time.Minute, Backoff: []time.Duration{2 * time.Minute}, Deadline: 10 * time.Minute}
	f, _, werr := skillRun(t, wait, func(int) bool { return false })
	err := werr()
	if appErrorType(err) != ErrDependencyUnavailable {
		t.Fatalf("workflow error = %v, want DependencyUnavailable", err)
	}
	if msg := causeText(err); msg == "" || !strings.Contains(msg, "Blob store stayed unreachable for ") || !strings.Contains(msg, "while activating skill 'pdf'") {
		t.Fatalf("message = %q", msg)
	}
	if st := f.lastStatus(parentTask); st.Status != StatusFailed {
		t.Fatalf("final status = %+v", st)
	}
	for _, e := range f.events(parentTask) {
		if e == domain.EventTaskInfraRecovered {
			t.Fatal("a run that gave up must not report the service recovered")
		}
	}
}

func TestSpanFormatsWholeUnits(t *testing.T) {
	for d, want := range map[time.Duration]string{2 * time.Hour: "2 h", 10 * time.Minute: "10 min", 75 * time.Second: "75 s"} {
		if got := span(d); got != want {
			t.Errorf("span(%v) = %q, want %q", d, got, want)
		}
	}
}

// sandboxDown answers a tool call with SandboxUnavailable for the first `down` attempts of each call.
func sandboxDown(down int) func(ToolCallRequest) (ToolCallResult, error) {
	return toolDown(down, ErrSandboxUnavailable, "Sandbox")
}

// toolDown answers a tool call with an outage of service for the first `down` attempts of each call.
func toolDown(down int, errType, service string) func(ToolCallRequest) (ToolCallResult, error) {
	var mu sync.Mutex
	seen := map[string]int{}
	return func(req ToolCallRequest) (ToolCallResult, error) {
		mu.Lock()
		seen[req.ToolCallID]++
		n := seen[req.ToolCallID]
		mu.Unlock()
		if n <= down {
			return ToolCallResult{}, temporal.NewApplicationError(service+" is unreachable", errType, map[string]any{"service": service})
		}
		return ToolCallResult{Success: true, Result: "found " + req.ToolCallID, Source: "mcp"}, nil
	}
}

func sandboxRun(t *testing.T, down int, deadline time.Duration, cs ...ToolCall) (*fakeRun, error) {
	t.Helper()
	f := newFakeRun()
	f.cfg.OutageWait = api.OutageWait{RetryWindow: time.Minute, Backoff: []time.Duration{time.Minute}, Deadline: deadline}
	f.llm[parentTask] = turns(calls(cs...), text("Done."))
	f.tool = sandboxDown(down)
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	return f, env.GetWorkflowError()
}

func TestAToolWhoseSandboxNeverStartedWaitsItOutAndTheModelNeverHears(t *testing.T) {
	f, err := sandboxRun(t, 4, time.Hour, ToolCall{ID: "c1", Name: "search", Arguments: `{}`})
	if err != nil {
		t.Fatalf("workflow failed: %v", err)
	}
	contains(t, f.events(parentTask), domain.EventTaskAwaitingInfra, domain.EventTaskInfraRecovered)
	if awaiting := f.eventData(parentTask, domain.EventTaskAwaitingInfra); awaiting[0]["service"] != "Sandbox" {
		t.Fatalf("awaiting = %+v", awaiting[0])
	}
	contains(t, statusesOf(f, parentTask), StatusWaitingForInfra, "running", StatusCompleted)
	tools := f.messages(parentTask, "tool")
	if len(tools) != 1 || tools[0].Content != "found c1" {
		t.Fatalf("tool messages = %+v, want only the result", tools)
	}
}

func TestAnMCPServerThatCannotBeReachedIsWaitedOut(t *testing.T) {
	f := newFakeRun()
	f.cfg.OutageWait = api.OutageWait{RetryWindow: time.Minute, Backoff: []time.Duration{time.Minute}, Deadline: time.Hour}
	f.llm[parentTask] = turns(calls(ToolCall{ID: "c1", Name: "search", Arguments: `{}`}), text("Done."))
	f.tool = toolDown(4, ErrServiceUnreachable, "MCP server 'constractio'")
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if !env.IsWorkflowCompleted() || env.GetWorkflowError() != nil {
		t.Fatalf("workflow: %v", env.GetWorkflowError())
	}
	contains(t, f.events(parentTask), domain.EventTaskAwaitingInfra, domain.EventTaskInfraRecovered)
	if awaiting := f.eventData(parentTask, domain.EventTaskAwaitingInfra); awaiting[0]["service"] != "MCP server 'constractio'" {
		t.Fatalf("awaiting = %+v", awaiting[0])
	}
	if tools := f.messages(parentTask, "tool"); len(tools) != 1 || tools[0].Content != "found c1" {
		t.Fatalf("tool messages = %+v, want only the result", tools)
	}
}

func TestCallsSideBySideShareOneWaitForTheSandbox(t *testing.T) {
	f, err := sandboxRun(t, 4, time.Hour,
		ToolCall{ID: "c1", Name: "search", Arguments: `{"q":"a"}`},
		ToolCall{ID: "c2", Name: "search", Arguments: `{"q":"b"}`},
	)
	if err != nil {
		t.Fatalf("workflow failed: %v", err)
	}
	count := func(typ string) int {
		n := 0
		for _, e := range f.events(parentTask) {
			if e == typ {
				n++
			}
		}
		return n
	}
	if a, r := count(domain.EventTaskAwaitingInfra), count(domain.EventTaskInfraRecovered); a != 1 || r != 1 {
		t.Fatalf("awaiting %d, recovered %d: want one wait for both calls", a, r)
	}
	var got []string
	for _, m := range f.messages(parentTask, "tool") {
		got = append(got, m.ToolCallID+"="+m.Content)
	}
	if strings.Join(got, " ") != "c1=found c1 c2=found c2" {
		t.Fatalf("tool messages = %q", got)
	}
}

func TestARunGivesUpOnASandboxThatNeverComes(t *testing.T) {
	f, err := sandboxRun(t, 1000, 10*time.Minute, ToolCall{ID: "c1", Name: "search", Arguments: `{}`})
	if appErrorType(err) != ErrDependencyUnavailable || !strings.Contains(causeText(err), "Sandbox stayed unreachable for ") {
		t.Fatalf("workflow error = %v, want DependencyUnavailable naming the sandbox", err)
	}
	if st := f.lastStatus(parentTask); st.Status != StatusFailed {
		t.Fatalf("final status = %+v", st)
	}
	for _, m := range f.messages(parentTask, "tool") {
		if strings.Contains(m.Content, "sandbox") || strings.Contains(m.Content, "Tool execution failed") {
			t.Fatalf("the model was told: %+v", m)
		}
	}
}

// A connection with nothing to give the run is told in the run's feed, not only the server log.
func TestAWithheldConnectionIsInTheRunsFeed(t *testing.T) {
	f := newFakeRun()
	f.cfg.WithheldConnections = []api.WithheldConnection{{ID: "i1", Name: "constractio", Reason: "Could not connect to the MCP server"}}
	f.llm[parentTask] = turns(text("Done."))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if !env.IsWorkflowCompleted() || env.GetWorkflowError() != nil {
		t.Fatalf("workflow: %v", env.GetWorkflowError())
	}
	got := f.eventData(parentTask, domain.EventConnectionWithheld)
	if len(got) != 1 || got[0]["connection_id"] != "i1" || got[0]["connection_name"] != "constractio" ||
		got[0]["reason"] != "Could not connect to the MCP server" {
		t.Fatalf("connection.withheld = %+v", got)
	}
}

func TestAWaitForRoomTriesOftenThenSlows(t *testing.T) {
	backoff := []time.Duration{time.Minute, 10 * time.Minute}
	noRoom := temporal.NewApplicationError("full", ErrServiceUnreachable, map[string]any{"service": "MCP", "no_capacity": true})
	down := temporal.NewApplicationError("down", ErrServiceUnreachable, map[string]any{"service": "MCP", "no_capacity": false})
	for _, c := range []struct {
		err   error
		tries int
		want  time.Duration
	}{{noRoom, 0, capacityQuickDelay}, {noRoom, capacityQuickTries, capacitySlowDelay}, {down, 0, time.Minute}, {down, 9, 10 * time.Minute}} {
		if got := outageDelay(backoff, c.tries, c.err); got != c.want {
			t.Errorf("try %d after %v waits %s, want %s", c.tries, c.err, got, c.want)
		}
	}
}

// A run waits for room without calling the model, says so, and gives its own
// room back once when it ends.
func TestARunWaitsForRoomAndGivesItsOwnBack(t *testing.T) {
	f := newFakeRun()
	f.cfg.OutageWait = api.OutageWait{RetryWindow: time.Minute, Backoff: []time.Duration{10 * time.Minute}, Deadline: 24 * time.Hour}
	f.llm[parentTask] = turns(calls(ToolCall{ID: "c1", Name: "search", Arguments: `{}`}), text("Done."))
	tries := 0
	f.tool = func(ToolCallRequest) (ToolCallResult, error) {
		if tries++; tries <= 9 {
			return ToolCallResult{}, temporal.NewApplicationError("no room", ErrServiceUnreachable,
				map[string]any{"service": "MCP server 'browser'", "no_capacity": true})
		}
		return ToolCallResult{Success: true, Result: "opened"}, nil
	}
	env := newEnv(t, f)
	var released []string
	env.SetOnChildWorkflowStartedListener(func(info *workflow.Info, _ workflow.Context, args converter.EncodedValues) {
		var req ReleaseTaskServersRequest
		if info.WorkflowType.Name != api.WorkflowReleaseTaskServers {
			return
		}
		if err := args.Get(&req); err != nil {
			t.Error(err)
		}
		released = append(released, req.TaskID)
	})
	began := env.Now()
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if !env.IsWorkflowCompleted() || env.GetWorkflowError() != nil {
		t.Fatalf("workflow: %v", env.GetWorkflowError())
	}
	awaiting := f.eventData(parentTask, domain.EventTaskAwaitingInfra)
	if len(awaiting) != 1 || !strings.Contains(fmt.Sprint(awaiting[0]["message"]), "has no room to start") {
		t.Errorf("awaiting = %+v", awaiting)
	}
	if waited := env.Now().Sub(began); waited > 5*time.Minute {
		t.Errorf("waited %s for three refusals", waited)
	}
	if len(released) != 1 || released[0] != parentTask {
		t.Errorf("released %q, want the run's task once", released)
	}
}
