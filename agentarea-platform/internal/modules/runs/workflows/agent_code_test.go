package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/code"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

var scriptEngine = code.NewEngine(2)

// scriptedRun is a run whose agent has the code tool over two connections: crm, whose
// deals are 1 to 5, and mail. The scripts are run by the real engine.
type scriptedRun struct {
	*fakeRun
	mu      sync.Mutex
	scripts map[string]code.Script
	answers map[string]map[int]code.Answer
	rounds  []RunScriptRequest
	// broken is the number of settled calls from which rounds fail; 0 for none.
	broken int
}

func newScriptedRun(t *testing.T) (*scriptedRun, *testsuite.TestWorkflowEnvironment) {
	t.Helper()
	f := &scriptedRun{fakeRun: newFakeRun(), scripts: map[string]code.Script{}, answers: map[string]map[int]code.Answer{}}
	def := func(name string) api.ToolDefinition {
		return api.ToolDefinition{Name: name, Description: name, Parameters: map[string]any{"type": "object",
			"properties": map[string]any{"id": map[string]any{"type": "integer"}}}}
	}
	mcp := func(id, raw string) api.ToolBinding {
		return api.ToolBinding{Source: "mcp", PolicyNames: []string{"conn:" + id + ":" + raw}, MCP: &api.MCPBinding{InstanceID: id, RawName: raw}}
	}
	run := api.ToolDefinition{Name: "code", Description: "Run code."}
	f.cfg.Tools = []api.ToolDefinition{run, def("mcp__crm__list"), def("mcp__crm__get"), def("mcp__mail__send")}
	f.cfg.ToolProviders = []api.ToolProvider{
		{Name: "agentarea/code", ProviderType: "code", Tools: []api.ToolDefinition{run}},
		{Name: "crm", ProviderType: "mcp", Namespace: "crm", Tools: f.cfg.Tools[1:3]},
		{Name: "mail", ProviderType: "mcp", Namespace: "mail", Tools: f.cfg.Tools[3:]},
	}
	f.cfg.Bindings = map[string]api.ToolBinding{
		"code":           {Source: "code", Code: &api.CodeBinding{Namespace: domain.CodeToolset, Method: "run"}},
		"mcp__crm__list": mcp("crm-1", "list"), "mcp__crm__get": mcp("crm-1", "get"), "mcp__mail__send": mcp("mail-1", "send"),
	}
	domain.MoveToCode(&f.cfg)
	f.tool = func(req ToolCallRequest) (ToolCallResult, error) {
		value, _ := json.Marshal(map[string]any{"id": req.Args["id"], "sum": 100})
		if req.ToolName == "mcp__crm__list" {
			value = []byte(`[1,2,3,4,5]`)
		}
		return f.keep(req, code.Answer{Tool: req.ToolName, Value: value}), nil
	}
	// The engine compiles on its first run, longer under the race detector than a workflow
	// test may stand still.
	if _, err := scriptEngine.Run(context.Background(), code.Script{JS: "export default async function script() {}"}, 0, nil); err != nil {
		t.Fatal(err)
	}
	env := newEnv(t, f.fakeRun)
	env.RegisterActivityWithOptions(f.runScript, activity.RegisterOptions{Name: api.ActivityRunScript})
	return f, env
}

func (f *scriptedRun) keep(req ToolCallRequest, a code.Answer) ToolCallResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.answers[req.Script] == nil {
		f.answers[req.Script] = map[int]code.Answer{}
	}
	f.answers[req.Script][req.ScriptCall] = a
	res := ToolCallResult{Success: a.Error == nil, Result: string(a.Value), Source: "mcp", Kept: true}
	if a.Error != nil {
		res.Error = *a.Error
	}
	return res
}

func (f *scriptedRun) runScript(ctx context.Context, req RunScriptRequest) (RunScriptResult, error) {
	f.mu.Lock()
	f.rounds = append(f.rounds, req)
	if f.broken > 0 && req.Settled >= f.broken {
		f.mu.Unlock()
		return RunScriptResult{}, errors.New("storage is down")
	}
	if req.Start != nil {
		js, err := scriptEngine.Compile(ctx, req.Start.Source)
		if err != nil {
			f.mu.Unlock()
			return RunScriptResult{Error: err.Error()}, nil
		}
		s := code.Script{JS: js, API: code.API{}, Now: req.Start.Now.UnixMilli()}
		for _, ns := range req.Start.Namespaces {
			s.API[ns.Name] = map[string]code.Method{}
			for _, t := range ns.Tools {
				s.API[ns.Name][t.Method] = code.Method{Tool: t.Tool, Type: t.Type}
			}
		}
		f.scripts[req.Script] = s
	}
	s, answers := f.scripts[req.Script], make([]code.Answer, req.Settled)
	for n, a := range f.answers[req.Script] {
		if n < req.Settled {
			answers[n] = a
		}
	}
	f.mu.Unlock()
	for _, r := range req.Refused {
		answers[r.N] = code.Answer{Tool: r.Tool, Error: &r.Error}
	}
	out, err := scriptEngine.Run(ctx, s, len(answers), func(context.Context) ([]code.Answer, error) { return answers, nil })
	if err != nil {
		return RunScriptResult{}, err
	}
	res := RunScriptResult{Success: out.Error == "", Result: out.Value, Error: out.Error}
	for _, c := range out.Pending {
		res.Pending = append(res.Pending, ScriptCall(c))
	}
	return res, nil
}

func (f *scriptedRun) script(source string) {
	raw, _ := json.Marshal(map[string]any{"code": source})
	f.llm[parentTask] = turns(calls(ToolCall{ID: "call-1", Name: "code", Arguments: string(raw)}), calls(complete("call-2", "done")))
}

// answer is the one thing the model read of the script.
func (f *scriptedRun) answer(t *testing.T) string {
	t.Helper()
	tools := f.messages(parentTask, "tool")
	if len(tools) == 0 || tools[0].ToolCallID != "call-1" {
		t.Fatalf("tool rows = %+v", tools)
	}
	for _, m := range tools {
		if strings.Contains(m.ToolCallID, ".") {
			t.Fatalf("a call of the script is in the conversation: %+v", m)
		}
	}
	return tools[0].Content
}

func (f *scriptedRun) called() []string {
	out := make([]string, len(f.toolCalls))
	for i, c := range f.toolCalls {
		out[i] = fmt.Sprint(c.ToolCallID, " ", c.ToolName, " ", c.Args["id"])
	}
	return out
}

const sumDeals = `
	const ids: number[] = await tools.crm.list();
	const deals = await Promise.all(ids.map((id) => tools.crm.get({ id })));
	return deals.reduce((n, d) => n + d.sum, 0);`

func TestAScriptsCallsAreMadeByTheRunAndOnlyItsResultReachesTheModel(t *testing.T) {
	f, env := newScriptedRun(t)
	f.script(sumDeals)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	if got := f.answer(t); got != "500" {
		t.Fatalf("the model read %q", got)
	}
	if len(f.toolCalls) != 6 || f.toolCalls[0].ToolCallID != "call-1.0" || f.toolCalls[0].Script == "" || f.toolCalls[0].Binding.MCP.InstanceID != "crm-1" {
		t.Fatalf("calls = %v", f.called())
	}
	var made, parents int
	for _, e := range f.eventData(parentTask, domain.EventToolResult) {
		if e["parent_tool_call_id"] == "call-1" {
			parents++
			if r, _ := e["result"].(string); r == "" {
				t.Fatalf("event without its result: %+v", e)
			}
		}
		made++
	}
	if parents != 6 || made < 7 {
		t.Fatalf("%d results, %d of them the script's", made, parents)
	}
	if len(f.rounds) != 3 || f.rounds[1].Start != nil || f.rounds[2].Settled != 6 {
		t.Fatalf("rounds = %+v", f.rounds)
	}
}

func TestPolicyRefusesACallOfAScriptAsItRefusesTheModels(t *testing.T) {
	f, env := newScriptedRun(t)
	f.script(`try { await tools.mail.send({ id: 1 }); } catch (e) { return [e.name, e.message]; }`)
	req := request(nil)
	req.Policy.Tools = &api.ToolsPolicy{Denied: []string{"conn:mail-1:*"}}
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if len(f.toolCalls) != 0 {
		t.Fatalf("a denied call ran: %v", f.called())
	}
	if got := f.answer(t); got != `["ToolError","Tool call denied by policy: not permitted by policy"]` {
		t.Fatalf("the model read %q", got)
	}
	var denied bool
	for _, e := range f.eventData(parentTask, domain.EventToolResult) {
		denied = denied || (e["denied_by_policy"] == true && e["parent_tool_call_id"] == "call-1")
	}
	if !denied {
		t.Fatal("the refusal is not in the log")
	}
}

func TestACallOfAScriptWaitsForItsApprovalAndNothingRunsTwice(t *testing.T) {
	for _, approved := range []bool{true, false} {
		f, env := newScriptedRun(t)
		f.script(`await tools.crm.get({ id: 7 }); try { return await tools.mail.send({ id: 1 }); } catch (e) { return e.message; }`)
		req := request(nil)
		req.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"conn:mail-1:send"}}
		env.RegisterDelayedCallback(func() {
			v, err := env.QueryWorkflow(api.QueryPendingEscalation)
			if err != nil {
				t.Errorf("query: %v", err)
				return
			}
			var pending []api.PendingEscalationView
			if err := v.Get(&pending); err != nil || len(pending) != 1 || pending[0].ToolName != "mcp__mail__send" {
				t.Errorf("pending = %+v, %v", pending, err)
				return
			}
			env.SignalWorkflow(api.SignalResolveEscalation, api.ResolveEscalationSignal{
				EscalationID: pending[0].EscalationID, Approved: approved, ResolvedBy: "user-1", Comment: "not now",
			})
		}, 5*time.Hour)
		env.ExecuteWorkflow(AgentExecutionWorkflow, req)

		if res := result(t, env); !res.Success {
			t.Fatalf("result = %+v", res)
		}
		want, read := []string{"call-1.0 mcp__crm__get 7"}, "Tool call denied by human operator: not now"
		if approved {
			want, read = append(want, "call-1.1 mcp__mail__send 1"), `{"id":1,"sum":100}`
		}
		if got := f.called(); strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("approved=%v calls = %v", approved, got)
		}
		if got := f.answer(t); !strings.Contains(got, read) {
			t.Fatalf("approved=%v the model read %q", approved, got)
		}
	}
}

func TestAScriptThatFailsAfterCallsSaysSoAndDoesNotRepeatThem(t *testing.T) {
	f, env := newScriptedRun(t)
	f.script(`await tools.mail.send({ id: 1 }); return (null as any).x;`)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if got := f.answer(t); !strings.HasPrefix(got, "Tool failed: TypeError") {
		t.Fatalf("the model read %q", got)
	}
	if len(f.toolCalls) != 1 {
		t.Fatalf("calls = %v", f.called())
	}
}

func TestAnActivityThatFailsIsAnErrorInTheScript(t *testing.T) {
	f, env := newScriptedRun(t)
	keep := f.tool
	f.tool = func(req ToolCallRequest) (ToolCallResult, error) {
		if req.Args["id"] == 2.0 {
			return ToolCallResult{}, temporal.NewNonRetryableApplicationError("broken", "Broken", nil)
		}
		return keep(req)
	}
	f.script(`return (await Promise.allSettled([1, 2, 3].map((id) => tools.crm.get({ id })))).map((r) => r.status);`)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if got := f.answer(t); got != `["fulfilled","rejected","fulfilled"]` {
		t.Fatalf("the model read %q", got)
	}
}

func TestAScriptStopsAtTheRunsToolCallLimit(t *testing.T) {
	f, env := newScriptedRun(t)
	f.script(`for (let id = 0; ; id++) await tools.crm.get({ id });`)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	// The policy allows 20 calls; the code call is one of them.
	if len(f.toolCalls) != 19 {
		t.Fatalf("%d calls", len(f.toolCalls))
	}
	if got := f.answer(t); !strings.Contains(got, "would pass the 20 tool calls") || !strings.Contains(got, "19 calls were made") {
		t.Fatalf("the model read %q", got)
	}
}

func TestStoppingARunStopsItsScript(t *testing.T) {
	f, env := newScriptedRun(t)
	f.script(`await tools.crm.get({ id: 1 }); await tools.mail.send({ id: 1 });`)
	req := request(nil)
	req.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"conn:mail-1:send"}}
	env.RegisterDelayedCallback(env.CancelWorkflow, time.Hour)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if !temporal.IsCanceledError(env.GetWorkflowError()) {
		t.Fatalf("want cancelled, got %v", env.GetWorkflowError())
	}
	if got := f.answer(t); got != stoppedWhileRunning || len(f.toolCalls) != 1 {
		t.Fatalf("the model read %q after %v", got, f.called())
	}
}

func TestTheModelCannotCallAConnectionPastItsScript(t *testing.T) {
	f, env := newScriptedRun(t)
	f.llm[parentTask] = turns(calls(ToolCall{ID: "call-1", Name: "mcp__crm__get", Arguments: `{"id": 1}`}), calls(complete("call-2", "done")))
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if len(f.toolCalls) != 0 || !strings.Contains(f.answer(t), "not available to this agent") {
		t.Fatalf("calls %v, the model read %q", f.called(), f.answer(t))
	}
}

func TestAScriptThePlatformCannotFinishSaysWhatItDid(t *testing.T) {
	f, env := newScriptedRun(t)
	f.broken = 1
	f.script(`await tools.mail.send({ id: 1 }); return 1;`)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if got := f.answer(t); !strings.Contains(got, "Its 1 calls were made and stay done") {
		t.Fatalf("the model read %q", got)
	}
}

// What a script logs or throws can be customer data; an event is read by more people than
// the conversation is.
func TestTheEventOfAFailedScriptDoesNotCarryItsErrorsText(t *testing.T) {
	f, env := newScriptedRun(t)
	f.script(`throw new Error("the card is 4111");`)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if got := f.answer(t); !strings.Contains(got, "4111") {
		t.Fatalf("the model read %q", got)
	}
	for _, e := range f.eventData(parentTask, domain.EventToolResult) {
		delete(e, "arguments")
		if raw, _ := json.Marshal(e); strings.Contains(string(raw), "4111") {
			t.Fatalf("event %s", raw)
		}
	}
}

func TestAScriptStopsWhenItsAnswersAreTooLargeTogether(t *testing.T) {
	f, env := newScriptedRun(t)
	keep := f.tool
	f.tool = func(req ToolCallRequest) (ToolCallResult, error) {
		res, err := keep(req)
		res.AnswerBytes = 6 << 20
		return res, err
	}
	f.script(`for (let id = 0; ; id++) await tools.crm.get({ id });`)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if got := f.answer(t); len(f.toolCalls) != 3 || !strings.Contains(got, "more than 16 MB together. 3 calls were made") {
		t.Fatalf("%d calls, the model read %q", len(f.toolCalls), got)
	}
}
