package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

const (
	parentTask = "11111111-1111-1111-1111-111111111111"
	childTask  = "22222222-2222-2222-2222-222222222222"
)

type llmScript func(req LLMCallRequest, attempt int32) (LLMCallResult, error)

type fakeRun struct {
	monthlySpend MonthlySpendCapResult
	released     []string
	mu           sync.Mutex
	cfg          api.RunConfig
	rows         map[string][]LogRow
	live         map[string][]string
	statuses     map[string][]TaskStatus
	llm          map[string]llmScript
	llmCalls     map[string]int
	compacts     int
	toolCalls    []ToolCallRequest
	tool         func(ToolCallRequest) (ToolCallResult, error)
	created      []CreateDelegationTaskRequest
	opened       []string
	// refuse answers why a subtask is not created, by the step it does.
	refuse map[string]string
	// room is how many steps may run at once, 0 for any number.
	room       int
	continued  []ContinueDelegationTaskRequest
	handedOver []HandOverFilesRequest
	// closed are the subtasks a parent closed after their run left them open.
	closed []CloseStoppedTaskRequest
	// handOverErr fails handing a subtask its parent's files, before its run starts.
	handOverErr error
	delivered   []DeliverFilesRequest
	// deliver is what a child's outputs/ delivery answers, by child task.
	deliver map[string][]DeliveredFile
	// files is each task's store when a test keeps one: validation then finds only what is there.
	files     map[string]map[string]bool
	validated []ArtifactValidationRequest
	client    string
	remoteGet func(RemoteTaskRequest) (ToolCallResult, error)
	gets      []RemoteTaskRequest
	cancels   []RemoteTaskRequest
	resolves  []ResolveRunConfigRequest
	// resolveErr, when set, is what resolving the config answers.
	resolveErr error
	// noTurnMark is a record activity from before follow-up turns were marked.
	noTurnMark bool
	// resume is what continuing a subtask answers; the zero value is a subtask one turn in.
	resume *RunResume
	// spends is what the ledger answers for a delegated task's spend, one per read; 0.02 after.
	spends []string
	// spendErr, when set, is what the ledger answers instead.
	spendErr error
}

func newFakeRun() *fakeRun {
	return &fakeRun{
		cfg: testConfig(), rows: map[string][]LogRow{}, live: map[string][]string{}, statuses: map[string][]TaskStatus{},
		llm: map[string]llmScript{}, llmCalls: map[string]int{},
		tool: func(ToolCallRequest) (ToolCallResult, error) {
			return ToolCallResult{Success: true, Result: "found it", Source: "mcp"}, nil
		},
	}
}

func intp(v int) *int { return &v }

func testPolicy() api.Policy {
	return api.Policy{
		Budget:    &api.BudgetPolicy{RunBudget: ptr(money.MustParse("10"))},
		Tokens:    &api.TokenPolicy{MaxTokens: intp(1_000_000)},
		Execution: &api.ExecutionPolicy{MaxModelTurns: intp(6), MaxToolCallsPerTurn: intp(5), MaxToolCallsTotal: intp(20)},
	}
}

func testConfig() api.RunConfig {
	return api.RunConfig{
		Agent:    api.AgentSpec{ID: "agent-1", Name: "Researcher", Instruction: "Be useful.", ModelID: "model-1"},
		Model:    api.ResolvedModel{ModelID: "model-1", ModelName: "test-model", ContextWindow: 100_000},
		Tools:    []api.ToolDefinition{{Name: "search", Description: "Search", Parameters: map[string]any{"type": "object"}}},
		Bindings: map[string]api.ToolBinding{"search": {Source: "mcp", MCP: &api.MCPBinding{InstanceID: "mcp-1", RawName: "search"}}},
	}
}

func (f *fakeRun) resolve(_ context.Context, req ResolveRunConfigRequest) (api.RunConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resolves = append(f.resolves, req)
	if f.resolveErr != nil {
		return api.RunConfig{}, f.resolveErr
	}
	return f.cfg, nil
}

func (f *fakeRun) record(_ context.Context, req RecordRequest) (RecordResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rows[req.TaskID] = append(f.rows[req.TaskID], req.Rows...)
	for _, e := range req.Live {
		f.live[req.TaskID] = append(f.live[req.TaskID], e.Type)
	}
	if req.Status != nil {
		f.statuses[req.TaskID] = append(f.statuses[req.TaskID], *req.Status)
	}
	return RecordResult{Rows: len(req.Rows), TurnStart: req.TurnStart && !f.noTurnMark}, nil
}

func (f *fakeRun) callLLM(ctx context.Context, req LLMCallRequest) (LLMCallResult, error) {
	f.mu.Lock()
	f.llmCalls[req.TaskID]++
	n := f.llmCalls[req.TaskID]
	script := f.llm[req.TaskID]
	f.mu.Unlock()
	if script == nil {
		return LLMCallResult{}, errors.New("no model script for task " + req.TaskID)
	}
	res, err := script(req, activity.GetInfo(ctx).Attempt)
	if err == nil && res.Usage.TotalTokens == 0 {
		res.Usage = LLMUsage{PromptTokens: 100 * int64(n), CompletionTokens: 10, TotalTokens: 100*int64(n) + 10}
		res.Cost = money.MustParse("0.01")
		res.Currency = "USD"
	}
	return res, err
}

func (f *fakeRun) executeTool(_ context.Context, req ToolCallRequest) (ToolCallResult, error) {
	f.mu.Lock()
	f.toolCalls = append(f.toolCalls, req)
	f.mu.Unlock()
	return f.tool(req)
}

func (f *fakeRun) getRemoteTask(_ context.Context, req RemoteTaskRequest) (ToolCallResult, error) {
	f.mu.Lock()
	f.gets = append(f.gets, req)
	get := f.remoteGet
	f.mu.Unlock()
	if get == nil {
		return ToolCallResult{}, errors.New("no remote agent in this test")
	}
	return get(req)
}

func (f *fakeRun) cancelRemoteTask(_ context.Context, req RemoteTaskRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancels = append(f.cancels, req)
	return nil
}

func (f *fakeRun) write(task, path string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.files[task] == nil {
		f.files[task] = map[string]bool{}
	}
	f.files[task][path] = true
}

func (f *fakeRun) validate(_ context.Context, req ArtifactValidationRequest) (ArtifactValidationResult, error) {
	f.mu.Lock()
	f.validated = append(f.validated, req)
	store := f.files
	f.mu.Unlock()
	if store != nil {
		var issues []ArtifactIssue
		for _, p := range req.DeclaredPaths {
			if !store[req.TaskID][p] {
				issues = append(issues, ArtifactIssue{Path: p, Validator: "published_artifact", Code: "artifact_missing", Message: "file not found: " + p})
			}
		}
		if len(issues) > 0 {
			return ArtifactValidationResult{State: "failed", Generation: 1, Issues: issues}, nil
		}
	}
	ev := make([]ArtifactEvidence, 0, len(req.DeclaredPaths))
	for _, p := range req.DeclaredPaths {
		ev = append(ev, ArtifactEvidence{Path: p, Validator: "exists"})
	}
	return ArtifactValidationResult{State: "passed", Generation: 1, Evidence: ev}, nil
}

func (f *fakeRun) spendCap(_ context.Context, _ MonthlySpendCapRequest) (MonthlySpendCapResult, error) {
	return f.monthlySpend, nil
}

func (f *fakeRun) compact(_ context.Context, _ CompactMessagesRequest) (CompactMessagesResult, error) {
	f.mu.Lock()
	f.compacts++
	f.mu.Unlock()
	return CompactMessagesResult{}, nil
}

func (f *fakeRun) createDelegation(_ context.Context, req CreateDelegationTaskRequest) (CreateDelegationTaskResult, error) {
	f.mu.Lock()
	f.created = append(f.created, req)
	f.mu.Unlock()
	if req.Step != nil {
		if why := f.refuse[req.Step.Key]; why != "" {
			return CreateDelegationTaskResult{Status: "failed", Error: why}, nil
		}
		if f.room > 0 && f.openSteps() >= f.room {
			return CreateDelegationTaskResult{Status: "failed", Error: "3 tasks already run", NoRoom: true}, nil
		}
		policy := testPolicy()
		policy.Budget.RunBudget = req.RunBudget
		f.mu.Lock()
		f.opened = append(f.opened, stepTask(req.Step.Key))
		f.mu.Unlock()
		return CreateDelegationTaskResult{Status: "created", TaskID: stepTask(req.Step.Key), Policy: policy}, nil
	}
	return CreateDelegationTaskResult{Status: "created", TaskID: childTask, Policy: testPolicy(), RunnerClientID: f.client}, nil
}

// openSteps are the steps' tasks that were created and did not end.
func (f *fakeRun) openSteps() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, task := range f.opened {
		if s := f.statuses[task]; len(s) == 0 || (s[len(s)-1].Status != "completed" && s[len(s)-1].Status != StatusFailed) {
			n++
		}
	}
	return n
}

func (f *fakeRun) continueDelegation(_ context.Context, req ContinueDelegationTaskRequest) (ContinueDelegationTaskResult, error) {
	f.mu.Lock()
	f.continued = append(f.continued, req)
	resume := RunResume{Snapshot: ResumeSnapshot{NextSeq: 4, CurrentIteration: 1}}
	if f.resume != nil {
		resume = *f.resume
	}
	f.mu.Unlock()
	return ContinueDelegationTaskResult{Created: CreateDelegationTaskResult{Status: "created", TaskID: req.ChildTaskID, Policy: testPolicy(), RunnerClientID: f.client},
		Resume: resume}, nil
}

func (f *fakeRun) closeStopped(_ context.Context, req CloseStoppedTaskRequest) (CloseStoppedTaskResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, req)
	return CloseStoppedTaskResult{Closed: true}, nil
}

func (f *fakeRun) handOver(_ context.Context, req HandOverFilesRequest) (HandOverFilesResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.handedOver = append(f.handedOver, req)
	if f.handOverErr != nil {
		return HandOverFilesResult{}, f.handOverErr
	}
	return HandOverFilesResult{Base: map[string]string{"outputs/estimate.json": "v1"}}, nil
}

// deliverFiles answers f.deliver, or over a fake store copies the child's outputs/ into the parent.
func (f *fakeRun) deliverFiles(_ context.Context, req DeliverFilesRequest) (DeliverFilesResult, error) {
	f.mu.Lock()
	f.delivered = append(f.delivered, req)
	out := DeliverFilesResult{Files: f.deliver[req.ChildTaskID]}
	var moved []string
	for p := range f.files[req.ChildTaskID] {
		if strings.HasPrefix(p, "outputs/") {
			moved = append(moved, p)
		}
	}
	f.mu.Unlock()
	for _, p := range moved {
		f.write(req.ParentTaskID, p)
		out.Files = append(out.Files, DeliveredFile{Path: p})
	}
	return out, nil
}

func (f *fakeRun) delegatedSpend(_ context.Context, _ DelegatedSpendRequest) (DelegatedSpendResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.spendErr != nil {
		return DelegatedSpendResult{}, f.spendErr
	}
	if len(f.spends) == 0 {
		return DelegatedSpendResult{Spent: money.MustParse("0.02")}, nil
	}
	s := f.spends[0]
	f.spends = f.spends[1:]
	return DelegatedSpendResult{Spent: money.MustParse(s)}, nil
}

func (f *fakeRun) updateSnapshot(_ context.Context, _ UpdateGovernanceSnapshotRequest) error {
	return nil
}

func (f *fakeRun) events(task string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, r := range f.rows[task] {
		if r.Kind == "event" {
			out = append(out, r.Name)
		}
	}
	return out
}

func (f *fakeRun) eventData(task, typ string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]any
	for _, r := range f.rows[task] {
		if r.Kind == "event" && r.Name == typ {
			out = append(out, r.Meta)
		}
	}
	return out
}

func (f *fakeRun) messages(task, role string) []LogRow {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []LogRow
	for _, r := range f.rows[task] {
		if r.Kind != "event" && r.Role == role {
			out = append(out, r)
		}
	}
	return out
}

func (f *fakeRun) lastStatus(task string) TaskStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.statuses[task]
	if len(s) == 0 {
		return TaskStatus{}
	}
	return s[len(s)-1]
}

func (f *fakeRun) releaseServers(_ context.Context, req ReleaseTaskServersRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.released = append(f.released, req.TaskID)
	return nil
}

func newEnv(t *testing.T, f *fakeRun) *testsuite.TestWorkflowEnvironment {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflowWithOptions(AgentExecutionWorkflow, workflow.RegisterOptions{Name: api.WorkflowAgentExecution})
	env.RegisterWorkflowWithOptions(ReleaseTaskServersWorkflow, workflow.RegisterOptions{Name: api.WorkflowReleaseTaskServers})
	env.RegisterWorkflowWithOptions(RemoteDelegationWorkflow, workflow.RegisterOptions{Name: api.WorkflowRemoteDelegation})
	for name, fn := range map[string]any{
		api.ActivityResolveRunConfig: f.resolve, api.ActivityRecord: f.record, api.ActivityCallLLM: f.callLLM,
		api.ActivityExecuteTool: f.executeTool, api.ActivityValidateArtifacts: f.validate,
		api.ActivityCheckMonthlySpendCap: f.spendCap, api.ActivityCompactMessages: f.compact,
		api.ActivityCreateDelegationTask: f.createDelegation, api.ActivityDelegatedTaskSpend: f.delegatedSpend,
		api.ActivityContinueDelegationTask: f.continueDelegation, api.ActivityCloseStoppedTask: f.closeStopped,
		api.ActivityHandOverFiles: f.handOver, api.ActivityDeliverFiles: f.deliverFiles,
		api.ActivityUpdateGovernanceSnapshot: f.updateSnapshot,
		api.ActivityGetRemoteTask:            f.getRemoteTask, api.ActivityCancelRemoteTask: f.cancelRemoteTask,
		api.ActivityReleaseTaskServers: f.releaseServers,
	} {
		env.RegisterActivityWithOptions(fn, activity.RegisterOptions{Name: name})
	}
	return env
}

func request(params map[string]any) AgentRunRequest {
	if params == nil {
		params = map[string]any{"session": map[string]any{"continue": false}}
	}
	return AgentRunRequest{
		TaskID: parentTask, AgentID: "agent-1", UserID: "user-1", WorkspaceID: "ws-1", TaskQuery: "Find the answer",
		TaskParameters: params, Policy: testPolicy(), WorkflowMetadata: map[string]any{},
	}
}

func text(s string) LLMCallResult {
	return LLMCallResult{Role: "assistant", Content: s, FinishReason: "stop"}
}

func calls(cs ...ToolCall) LLMCallResult {
	return LLMCallResult{Role: "assistant", ToolCalls: cs, FinishReason: "tool_calls"}
}

func turns(replies ...LLMCallResult) llmScript {
	var mu sync.Mutex
	i := 0
	return func(LLMCallRequest, int32) (LLMCallResult, error) {
		mu.Lock()
		defer mu.Unlock()
		if i >= len(replies) {
			return text("out of script"), nil
		}
		r := replies[i]
		i++
		return r, nil
	}
}

func complete(id, result string) ToolCall {
	return ToolCall{ID: id, Name: domain.ToolCompletion, Arguments: `{"result": "` + result + `"}`}
}

func result(t *testing.T, env *testsuite.TestWorkflowEnvironment) AgentRunResult {
	t.Helper()
	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("workflow failed: %v", err)
	}
	var res AgentRunResult
	if err := env.GetWorkflowResult(&res); err != nil {
		t.Fatal(err)
	}
	return res
}

func contains(t *testing.T, got []string, want ...string) {
	t.Helper()
	at := 0
	for _, g := range got {
		if at < len(want) && g == want[at] {
			at++
		}
	}
	if at < len(want) {
		t.Fatalf("events %v do not contain %v in order (missing %q)", got, want, want[at])
	}
}

func TestHappyRunCompletesFromATextReply(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(text("The answer is 42."))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	res := result(t, env)
	if !res.Success || res.Status != StatusCompleted || res.FinalResponse != "The answer is 42." {
		t.Fatalf("result = %+v", res)
	}
	contains(t, f.events(parentTask), domain.EventTaskStarted, domain.EventRuntimeDiscovered, domain.EventTurnStarted,
		domain.EventLLMCompleted, domain.EventArtifactValidationStarted, domain.EventArtifactValidationDone,
		domain.EventTurnCompleted, domain.EventTaskCompleted, domain.EventExecutionFinished)
	if live := f.live[parentTask]; len(live) == 0 || live[0] != domain.EventLLMStarted {
		t.Fatalf("live events = %v, want llm.call.started first", live)
	}
	if st := f.lastStatus(parentTask); st.Status != StatusCompleted || st.Response != "The answer is 42." || st.Resume == nil {
		t.Fatalf("final status = %+v", st)
	}
	sys := f.messages(parentTask, "system")
	if len(sys) != 1 || !strings.Contains(sys[0].Content, "Researcher") {
		t.Fatalf("system rows = %+v", sys)
	}
	if res.TotalCost.String() != "0.01" {
		t.Fatalf("total cost = %s", res.TotalCost)
	}
}

func TestToolCallRunsThroughTheToolActivity(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "call-1", Name: "search", Arguments: `{"q": "x"}`}),
		calls(complete("call-2", "done")),
	)
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	res := result(t, env)
	if !res.Success || res.FinalResponse != "done" || res.TotalToolCalls != 1 {
		t.Fatalf("result = %+v", res)
	}
	if len(f.toolCalls) != 1 || f.toolCalls[0].Args["q"] != "x" || f.toolCalls[0].Binding.MCP == nil {
		t.Fatalf("tool calls = %+v", f.toolCalls)
	}
	contains(t, f.events(parentTask), domain.EventToolCall, domain.EventToolResult, domain.EventTaskCompleted)
	tools := f.messages(parentTask, "tool")
	if len(tools) < 1 || tools[0].Content != "found it" || tools[0].ToolCallID != "call-1" {
		t.Fatalf("tool rows = %+v", tools)
	}
}

func TestReadFileIsABuiltInPolicyNeverGates(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "call-1", Name: domain.ToolReadFile, Arguments: `{"path": "inputs/tool-outputs/call_0.json", "grep": "x"}`}),
		calls(complete("call-2", "done")),
	)
	env := newEnv(t, f)
	req := request(nil)
	req.Policy.Tools = &api.ToolsPolicy{Allowed: []string{}, Denied: []string{"*"}}
	req.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"*"}}
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	if len(f.toolCalls) != 1 || !domain.IsReadFile(f.toolCalls[0].ToolName, f.toolCalls[0].Binding) || f.toolCalls[0].Args["grep"] != "x" {
		t.Fatalf("tool calls = %+v", f.toolCalls)
	}
	if tools := f.messages(parentTask, "tool"); len(tools) < 1 || tools[0].Content != "found it" {
		t.Fatalf("tool rows = %+v", tools)
	}
}

func TestApprovalWaitsForAPersonThenRunsTheTool(t *testing.T) {
	for _, approved := range []bool{true, false} {
		f := newFakeRun()
		f.llm[parentTask] = turns(
			calls(ToolCall{ID: "call-1", Name: "search", Arguments: `{"q": "x"}`}),
			calls(complete("call-2", "done")),
		)
		env := newEnv(t, f)
		req := request(nil)
		req.Policy.Approval = &api.ApprovalPolicy{EscalationRules: []string{"search"}}
		env.RegisterDelayedCallback(func() {
			v, err := env.QueryWorkflow(api.QueryPendingEscalation)
			if err != nil {
				t.Errorf("query: %v", err)
				return
			}
			var pending []api.PendingEscalationView
			if err := v.Get(&pending); err != nil || len(pending) != 1 {
				t.Errorf("pending = %+v, %v", pending, err)
				return
			}
			env.SignalWorkflow(api.SignalResolveEscalation, api.ResolveEscalationSignal{
				EscalationID: pending[0].EscalationID, Approved: approved, ResolvedBy: "user-1", Comment: "ok",
			})
		}, time.Hour)
		env.ExecuteWorkflow(AgentExecutionWorkflow, req)

		res := result(t, env)
		if !res.Success {
			t.Fatalf("approved=%v result = %+v", approved, res)
		}
		contains(t, f.events(parentTask), domain.EventApprovalRequested, domain.EventApprovalDecided, domain.EventToolResult)
		if approved && (len(f.toolCalls) != 1 || !f.toolCalls[0].PolicyApprovalGranted) {
			t.Fatalf("approved tool calls = %+v", f.toolCalls)
		}
		if !approved {
			if len(f.toolCalls) != 0 {
				t.Fatalf("denied call ran: %+v", f.toolCalls)
			}
			tools := f.messages(parentTask, "tool")
			if len(tools) == 0 || tools[0].Content != "Tool call denied by human operator: ok" {
				t.Fatalf("tool rows = %+v", tools)
			}
		}
		statuses := f.statuses[parentTask]
		if statuses[0].Status != "waiting_for_approval" || statuses[1].Status != "running" {
			t.Fatalf("statuses = %+v", statuses)
		}
	}
}

func TestCancelDuringAWaitStoresTheCancelledOutcome(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(calls(ToolCall{ID: "call-1", Name: domain.ToolWait, Arguments: `{"seconds": 7200, "reason": "render"}`}))
	env := newEnv(t, f)
	env.RegisterDelayedCallback(env.CancelWorkflow, 10*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if !env.IsWorkflowCompleted() || !temporal.IsCanceledError(env.GetWorkflowError()) {
		t.Fatalf("want cancelled, got %v", env.GetWorkflowError())
	}
	contains(t, f.events(parentTask), domain.EventToolCall, domain.EventToolResult, domain.EventTaskCancelled, domain.EventExecutionFinished)
	if st := f.lastStatus(parentTask); st.Status != StatusCancelled || st.FailureReason != "cancelled" {
		t.Fatalf("final status = %+v", st)
	}
	tools := f.messages(parentTask, "tool")
	if len(tools) != 1 || tools[0].Content != stoppedBeforeRunning {
		t.Fatalf("tool rows = %+v", tools)
	}
}

func TestPauseEndsAWaitAndResumeContinuesTheRun(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "call-1", Name: domain.ToolWait, Arguments: `{"seconds": 7200, "reason": "render"}`}),
		calls(complete("call-2", "done")),
	)
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() { env.SignalWorkflow(api.SignalPause, api.PauseSignal{Reason: "lunch"}) }, time.Minute)
	env.RegisterDelayedCallback(func() {
		v, err := env.QueryWorkflow(api.QueryCurrentState)
		if err != nil {
			t.Errorf("query: %v", err)
			return
		}
		var state map[string]any
		if err := v.Get(&state); err != nil || state["paused"] != true {
			t.Errorf("state = %v, %v", state, err)
		}
		env.SignalWorkflow(api.SignalResume, api.PauseSignal{})
	}, 3*time.Hour)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	res := result(t, env)
	if !res.Success || f.llmCalls[parentTask] != 2 {
		t.Fatalf("result = %+v, llm calls %d", res, f.llmCalls[parentTask])
	}
	contains(t, f.events(parentTask), domain.EventExecutionPaused, domain.EventToolResult, domain.EventExecutionResumed, domain.EventTaskCompleted)
	tools := f.messages(parentTask, "tool")
	if len(tools) == 0 || !strings.Contains(tools[0].Content, "the task was paused") {
		t.Fatalf("tool rows = %+v", tools)
	}
}

func TestAMonitoredStreamEventEndsAWaitAndTheModelReadsIt(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "call-1", Name: domain.ToolWait, Arguments: `{"seconds": 86400, "reason": "the client's reply"}`}),
		calls(complete("call-2", "done")),
	)
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage, Payload: map[string]any{
			"message": "## A stream you monitor received an event\n- Monitor: m1", "sender": map[string]any{"type": api.SenderStream, "id": "m1"},
		}})
	}, 2*time.Hour)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); !res.Success || f.llmCalls[parentTask] != 2 {
		t.Fatalf("result = %+v, llm calls %d", res, f.llmCalls[parentTask])
	}
	waited := f.eventData(parentTask, domain.EventToolResult)
	if len(waited) == 0 || waited[0]["woken_by"] != "stream_event" {
		t.Fatalf("wait result = %+v", waited)
	}
	tools := f.messages(parentTask, "tool")
	if len(tools) == 0 || !strings.Contains(tools[0].Content, "an event from a stream you monitor arrived") {
		t.Fatalf("tool rows = %+v", tools)
	}
	said := false
	for _, m := range f.messages(parentTask, "user") {
		said = said || strings.Contains(m.Content, "Monitor: m1")
	}
	if !said {
		t.Fatal("the model never saw the stream event")
	}
}

func TestModelCallRetriesThenAFatalErrorFailsTheTask(t *testing.T) {
	f := newFakeRun()
	attempts := 0
	f.llm[parentTask] = func(_ LLMCallRequest, attempt int32) (LLMCallResult, error) {
		attempts++
		if attempt == 1 {
			return LLMCallResult{}, errors.New("connection reset")
		}
		return text("recovered"), nil
	}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if res := result(t, env); !res.Success || attempts != 2 {
		t.Fatalf("result = %+v after %d attempts", res, attempts)
	}

	f = newFakeRun()
	f.llm[parentTask] = func(LLMCallRequest, int32) (LLMCallResult, error) {
		return LLMCallResult{}, temporal.NewNonRetryableApplicationError("401 unauthorized: bad api_key", "AuthenticationError", nil)
	}
	env = newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	if env.GetWorkflowError() == nil {
		t.Fatal("want the run to fail")
	}
	failed := f.eventData(parentTask, domain.EventLLMFailed)
	if len(failed) != 1 || failed[0]["error"] != "Authentication failed with the LLM provider. Please check your API key." {
		t.Fatalf("llm.call.failed = %+v", failed)
	}
	contains(t, f.events(parentTask), domain.EventLLMFailed, domain.EventTurnAborted, domain.EventTaskFailed)
	if st := f.lastStatus(parentTask); st.Status != StatusFailed || st.Resume == nil ||
		st.ErrorMessage != "Authentication failed with the LLM provider. Please check your API key." {
		t.Fatalf("final status = %+v", st)
	}
}

func TestDelegationRunsTheOtherAgentAsAChild(t *testing.T) {
	f := newFakeRun()
	f.cfg.Tools = append(f.cfg.Tools, api.ToolDefinition{Name: "delegate_to_helper", Parameters: map[string]any{"type": "object"}})
	f.cfg.Delegates = map[string]api.Delegate{"delegate_to_helper": {AgentID: "agent-2", AgentName: "helper"}}
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "call-1", Name: "delegate_to_helper", Arguments: `{"message": "summarize"}`}),
		calls(complete("call-2", "done")),
	)
	f.llm[childTask] = turns(text("child summary"))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	res := result(t, env)
	if !res.Success || res.TotalCost.String() != "0.03" {
		t.Fatalf("result = %+v", res)
	}
	if len(f.closed) != 0 {
		t.Fatalf("a subtask that recorded its own end was closed again: %+v", f.closed)
	}
	if len(f.created) != 1 || f.created[0].RunBudget.String() != "9.99" {
		t.Fatalf("created = %+v", f.created)
	}
	if !strings.HasPrefix(f.created[0].ExecutionID, "delegation-") {
		t.Fatalf("child workflow id = %q", f.created[0].ExecutionID)
	}
	contains(t, f.events(parentTask), domain.EventDelegationStarted, domain.EventDelegationCompleted, domain.EventTaskCompleted)
	tools := f.messages(parentTask, "tool")
	var envelope map[string]any
	if len(tools) == 0 || json.Unmarshal([]byte(tools[0].Content), &envelope) != nil || envelope["final_response"] != "child summary" {
		t.Fatalf("tool rows = %+v", tools)
	}
	if st := f.lastStatus(childTask); st.Status != StatusCompleted || st.Resume != nil {
		t.Fatalf("child status = %+v", st)
	}
}

func TestASubtaskWorksOnFilesOfItsOwnAndDeliversItsOutputs(t *testing.T) {
	f := newFakeRun()
	f.cfg.Tools = append(f.cfg.Tools, api.ToolDefinition{Name: "delegate_to_helper", Parameters: map[string]any{"type": "object"}})
	f.cfg.Delegates = map[string]api.Delegate{"delegate_to_helper": {AgentID: "agent-2", AgentName: "helper"}}
	f.deliver = map[string][]DeliveredFile{childTask: {{Path: "outputs/estimate (2).json", Wanted: "outputs/estimate.json"}}}
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "call-1", Name: "delegate_to_helper", Arguments: `{"message": "the bathroom"}`}),
		calls(complete("call-2", "done")),
	)
	f.llm[childTask] = turns(text("bathroom: 46 800"))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	if len(f.created) != 1 || !f.created[0].OwnFiles || f.created[0].WorkspaceTaskID != parentTask {
		t.Fatalf("created %+v: the child gets files of its own, handed over from the parent", f.created)
	}
	if len(f.handedOver) != 1 || f.handedOver[0].ParentTaskID != parentTask || f.handedOver[0].ChildTaskID != childTask {
		t.Fatalf("handed over %+v", f.handedOver)
	}
	if len(f.delivered) != 1 || f.delivered[0].ChildTaskID != childTask || f.delivered[0].ParentTaskID != parentTask || f.delivered[0].Base["outputs/estimate.json"] != "v1" {
		t.Fatalf("delivered %+v: the child delivers against what it was handed", f.delivered)
	}
	tools := f.messages(parentTask, "tool")
	var envelope map[string]any
	if len(tools) == 0 || json.Unmarshal([]byte(tools[0].Content), &envelope) != nil {
		t.Fatalf("tool rows = %+v", tools)
	}
	files, _ := envelope["files"].([]any)
	note, _ := files[0].(map[string]any)
	if len(files) != 1 || note["path"] != "outputs/estimate (2).json" || !strings.Contains(note["note"].(string), "outputs/estimate.json") {
		t.Fatalf("the parent hears %v, want where the file went and why", envelope["files"])
	}
}

func TestADelegationWithATaskIDContinuesThatSubtask(t *testing.T) {
	f := newFakeRun()
	f.cfg.Tools = append(f.cfg.Tools, api.ToolDefinition{Name: "delegate_to_helper", Parameters: map[string]any{"type": "object"}})
	f.cfg.Delegates = map[string]api.Delegate{"delegate_to_helper": {AgentID: "agent-2", AgentName: "helper"}}
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "call-1", Name: "delegate_to_helper", Arguments: `{"message": "Санузел 4 м², плитка до потолка", "task_id": "` + childTask + `"}`}),
		calls(complete("call-2", "done")),
	)
	f.llm[childTask] = turns(text("пересчитал"))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	if len(f.created) != 0 || len(f.continued) != 1 || f.continued[0].ChildTaskID != childTask || f.continued[0].ParentTaskID != parentTask {
		t.Fatalf("created %+v, continued %+v", f.created, f.continued)
	}
	if id := f.continued[0].ExecutionID; !strings.HasPrefix(id, "delegation-") || !strings.HasSuffix(id, "-call-1") {
		t.Fatalf("the continued subtask should be stored under the workflow it runs in, got %q", id)
	}
	started := f.eventData(parentTask, domain.EventDelegationStarted)
	if len(started) != 1 || started[0]["continued"] != true || started[0]["child_task_id"] != childTask {
		t.Fatalf("delegation.started = %+v", started)
	}
	heard := false
	for _, m := range f.messages(childTask, "user") {
		heard = heard || strings.Contains(m.Content, "плитка до потолка")
	}
	if !heard {
		t.Fatalf("the continued subtask did not get the message: %+v", f.messages(childTask, "user"))
	}
	received := f.eventData(childTask, domain.EventCommandReceived)
	if len(received) != 1 || received[0]["command"] != api.CommandQueueMessage || received[0]["resumed"] != true {
		t.Fatalf("a message that reopens a closed task is a command the feed shows, got %+v", received)
	}
	queued := f.eventData(childTask, domain.EventMessageQueued)
	if len(queued) != 1 || fmt.Sprint(queued[0]["sender"]) != fmt.Sprint(map[string]string{"type": "agent", "id": "agent-1"}) {
		t.Fatalf("message.queued should name who sent it, got %+v", queued)
	}
}

func TestAFailedDelegateChargesItsSpendNotItsReserve(t *testing.T) {
	f := newFakeRun()
	f.cfg.Tools = append(f.cfg.Tools, api.ToolDefinition{Name: "delegate_to_helper", Parameters: map[string]any{"type": "object"}})
	f.cfg.Delegates = map[string]api.Delegate{"delegate_to_helper": {AgentID: "agent-2", AgentName: "helper"}}
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "call-1", Name: "delegate_to_helper", Arguments: `{"message": "summarize"}`}),
		calls(complete("call-2", "the helper failed")),
	)
	f.llm[childTask] = func(LLMCallRequest, int32) (LLMCallResult, error) {
		return LLMCallResult{}, temporal.NewNonRetryableApplicationError("413 request too large", "BadRequest", nil)
	}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	res := result(t, env)
	if !res.Success || res.TotalCost.String() != "0.04" {
		t.Fatalf("result = %+v", res)
	}
	started := f.eventData(parentTask, domain.EventDelegationStarted)
	if len(started) != 1 || started[0]["reserved_budget"] != "9.99" {
		t.Fatalf("delegation.started = %+v", started)
	}
	failed := f.eventData(parentTask, domain.EventDelegationFailed)
	if len(failed) != 1 || failed[0]["child_task_id"] != childTask || failed[0]["child_cost"] != 0.02 || failed[0]["reserved_budget"] != "9.99" {
		t.Fatalf("delegation.failed = %+v", failed)
	}
	if failed[0]["error"] != "413 request too large" {
		t.Fatalf("the parent should hear why the subtask failed, got %q", failed[0]["error"])
	}
	if len(f.closed) != 1 || f.closed[0].TaskID != childTask || f.closed[0].Status != "failed" || f.closed[0].Reason != "413 request too large" {
		t.Fatalf("a failed subtask is closed if its run left it open, got %+v", f.closed)
	}
}

func TestASubtaskWhoseRunNeverStartedIsClosed(t *testing.T) {
	f := newFakeRun()
	f.cfg.Tools = append(f.cfg.Tools, api.ToolDefinition{Name: "delegate_to_helper", Parameters: map[string]any{"type": "object"}})
	f.cfg.Delegates = map[string]api.Delegate{"delegate_to_helper": {AgentID: "agent-2", AgentName: "helper"}}
	f.handOverErr = temporal.NewNonRetryableApplicationError("files unavailable", "Unavailable", nil)
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "call-1", Name: "delegate_to_helper", Arguments: `{"message": "summarize"}`}),
		calls(complete("call-2", "the helper never started")),
	)
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	if f.llmCalls[childTask] != 0 {
		t.Fatalf("the subtask ran %d turns; its run should not have started", f.llmCalls[childTask])
	}
	if len(f.closed) != 1 || f.closed[0].TaskID != childTask {
		t.Fatalf("a subtask created but never started should be closed, got %+v", f.closed)
	}
}

func TestContinueAsNewCarriesTheRunIntoTheNextExecution(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(text("first"), text("second"))
	env := newEnv(t, f)
	env.SetContinueAsNewSuggested(true)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	can, ok := errors.AsType[*workflow.ContinueAsNewError](env.GetWorkflowError())
	if !ok {
		t.Fatalf("want continue-as-new, got %v", env.GetWorkflowError())
	}
	contains(t, f.events(parentTask), domain.EventTaskStarted, domain.EventExecutionContinuedAsNew)
	var next AgentRunRequest
	if err := converter.GetDefaultDataConverter().FromPayloads(can.Input, &next); err != nil {
		t.Fatal(err)
	}
	if next.Continued == nil || next.Continued.Config.Model.ContextWindow != 100_000 || len(next.Continued.Tools) == 0 {
		t.Fatalf("continued state = %+v", next.Continued)
	}

	env = newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, next)
	res := result(t, env)
	if !res.Success || res.FinalResponse != "first" {
		t.Fatalf("result = %+v", res)
	}
	if got := f.eventData(parentTask, domain.EventTaskStarted); len(got) != 1 {
		t.Fatalf("task.started recorded %d times", len(got))
	}
}

func TestUnansweredInputRequestBlocksTheRunAfterItsTimeout(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(calls(ToolCall{ID: "call-1", Name: domain.ToolRequestUserInput, Arguments: `{"question": "Which city?"}`}))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	res := result(t, env)
	if res.Success || res.Status != StatusBlocked || res.FailureReason != "input_timeout" {
		t.Fatalf("result = %+v", res)
	}
	contains(t, f.events(parentTask), domain.EventInputRequest, domain.EventTaskFailed)
	if st := f.lastStatus(parentTask); st.Status != StatusBlocked || st.Resume != nil {
		t.Fatalf("final status = %+v", st)
	}
}

func TestSubmittedInputAnswersTheRequest(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "call-1", Name: domain.ToolRequestUserInput, Arguments: `{"question": "Which city?"}`}),
		calls(complete("call-2", "Paris it is")),
	)
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() {
		data := f.eventData(parentTask, domain.EventInputRequest)
		if len(data) != 1 {
			t.Errorf("input.request = %+v", data)
			return
		}
		env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandSubmitUserInput, Payload: map[string]any{
			"input_request_id": data[0]["input_request_id"], "answers": map[string]any{"answer": "Paris"},
		}})
	}, time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); !res.Success || res.FinalResponse != "Paris it is" {
		t.Fatalf("result = %+v", res)
	}
	contains(t, f.events(parentTask), domain.EventInputRequest, domain.EventInputSubmitted, domain.EventInputResponse, domain.EventTaskCompleted)
	tools := f.messages(parentTask, "tool")
	if len(tools) == 0 || !strings.Contains(tools[0].Content, `"answers": {"answer": "Paris"}`) {
		t.Fatalf("tool rows = %+v", tools)
	}
}

func TestIterationLimitWaitsForAContinuationGrant(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "c1", Name: "search", Arguments: `{}`}),
		calls(ToolCall{ID: "c2", Name: "search", Arguments: `{}`}),
		calls(complete("c3", "finally")),
	)
	env := newEnv(t, f)
	req := request(nil)
	req.Policy.Execution.MaxModelTurns = intp(2)
	next := testPolicy()
	next.Execution.MaxModelTurns = intp(3)
	var granted api.ContinueExecutionResult
	env.RegisterDelayedCallback(func() {
		env.UpdateWorkflow(api.UpdateContinueExecution, "grant-1", &testsuite.TestUpdateCallback{
			OnAccept: func() {},
			OnReject: func(err error) { t.Errorf("rejected: %v", err) },
			OnComplete: func(v any, err error) {
				if err != nil {
					t.Errorf("update failed: %v", err)
					return
				}
				granted, _ = v.(api.ContinueExecutionResult)
			},
		}, api.ContinueExecution{AdditionalIterations: 1, Policy: &next,
			Governance: &api.GovernanceSnapshot{Revision: 2, EffectivePolicy: next}})
	}, time.Hour)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	res := result(t, env)
	if !res.Success || res.FinalResponse != "finally" || !granted.Accepted || granted.MaxIterations != 3 {
		t.Fatalf("result = %+v, grant = %+v", res, granted)
	}
	contains(t, f.events(parentTask), domain.EventTaskAwaitingContinuation, domain.EventTaskContinued, domain.EventTaskCompleted)
}

func sessionRequest() AgentRunRequest {
	return request(map[string]any{"session": map[string]any{"continue": true, "idle_timeout_seconds": 3600}})
}

// redeploy changes the agent between turns: a new tool, a new prompt, then the owner's next message.
func redeploy(f *fakeRun, env *testsuite.TestWorkflowEnvironment) {
	f.mu.Lock()
	f.cfg.Agent.Instruction = "Use the shell."
	f.cfg.Tools = append(f.cfg.Tools, api.ToolDefinition{Name: "shell", Description: "Run a command", Parameters: map[string]any{"type": "object"}})
	f.cfg.Bindings = map[string]api.ToolBinding{
		"search": f.cfg.Bindings["search"],
		"shell":  {Source: "mcp", MCP: &api.MCPBinding{InstanceID: "mcp-2", RawName: "shell"}},
	}
	f.mu.Unlock()
	env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage, Payload: map[string]any{"message": "list the files"}})
}

func offeredTools(req LLMCallRequest) []string {
	var names []string
	for _, t := range req.Tools {
		names = append(names, t.Name)
	}
	return names
}

func TestTheProjectsInstructionsFollowTheAgentsOwnInThePrompt(t *testing.T) {
	f := newFakeRun()
	f.cfg.Agent.Instruction = "Sell politely."
	f.cfg.ProjectInstructions = []string{
		"<project name=\"Company\">\nWrite in Russian.\n</project>",
		"<project name=\"Sales\">\nPrices are in prices.md.\n</project>",
	}
	f.llm[parentTask] = turns(calls(complete("c1", "done")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	want := "Sell politely.\n\n<project_instructions>\n<project name=\"Company\">\nWrite in Russian.\n</project>\n" +
		"<project name=\"Sales\">\nPrices are in prices.md.\n</project>\n</project_instructions>"
	sys := f.messages(parentTask, "system")
	if len(sys) != 1 || !strings.Contains(sys[0].Content, want) {
		t.Fatalf("system rows = %+v", sys)
	}
}

func TestAFollowUpTurnRunsOnTheAgentsCurrentConfig(t *testing.T) {
	f := newFakeRun()
	var offered [][]string
	replies := turns(
		calls(complete("c1", "first answer")),
		calls(ToolCall{ID: "c2", Name: "shell", Arguments: `{"command": "ls"}`}),
		calls(complete("c3", "second answer")),
	)
	f.llm[parentTask] = func(req LLMCallRequest, attempt int32) (LLMCallResult, error) {
		offered = append(offered, offeredTools(req))
		return replies(req, attempt)
	}
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() { redeploy(f, env) }, 10*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, sessionRequest())

	if res := result(t, env); !res.Success || res.FinalResponse != "second answer" {
		t.Fatalf("result = %+v", res)
	}
	if len(offered) != 3 || slices.Contains(offered[0], "shell") || !slices.Contains(offered[1], "shell") {
		t.Fatalf("tools offered per model call = %v", offered)
	}
	if len(f.toolCalls) != 1 || f.toolCalls[0].Binding.MCP == nil || f.toolCalls[0].Binding.MCP.InstanceID != "mcp-2" {
		t.Fatalf("tool calls = %+v", f.toolCalls)
	}
	if len(f.resolves) != 2 || f.resolves[1].TaskID != parentTask || f.resolves[1].Policy.Budget == nil {
		t.Fatalf("config resolved %d times: %+v", len(f.resolves), f.resolves)
	}
	sys := f.messages(parentTask, "system")
	if len(sys) != 2 || strings.Contains(sys[0].Content, "Use the shell.") || !strings.Contains(sys[1].Content, "Use the shell.") {
		t.Fatalf("system rows = %+v", sys)
	}
}

func TestAFollowUpOfAnArchivedAgentFailsTheTurn(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(calls(complete("c1", "first answer")))
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() {
		f.mu.Lock()
		f.resolveErr = temporal.NewNonRetryableApplicationError("agent agent-1 is archived", "AgentArchived", nil)
		f.mu.Unlock()
		env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage, Payload: map[string]any{"message": "again"}})
	}, 10*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, sessionRequest())

	if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), "archived") {
		t.Fatalf("want the turn to fail on the archived agent, got %v", err)
	}
	if f.llmCalls[parentTask] != 1 {
		t.Fatalf("model called %d times", f.llmCalls[parentTask])
	}
	failed := f.eventData(parentTask, domain.EventTaskFailed)
	if len(failed) != 1 || !strings.Contains(fmt.Sprint(failed[0]["error_detail"], failed[0]["error"]), "archived") {
		t.Fatalf("task.failed = %+v", failed)
	}
	if st := f.lastStatus(parentTask); st.Status != StatusFailed {
		t.Fatalf("final status = %+v", st)
	}
}

// A history recorded before turns were marked has no mark on its follow-up records, so it replays
// on the config the run started with and schedules no activity the history lacks.
func TestAnUnmarkedFollowUpKeepsTheStartingConfig(t *testing.T) {
	f := newFakeRun()
	f.noTurnMark = true
	var offered [][]string
	replies := turns(calls(complete("c1", "first answer")), calls(complete("c2", "second answer")))
	f.llm[parentTask] = func(req LLMCallRequest, attempt int32) (LLMCallResult, error) {
		offered = append(offered, offeredTools(req))
		return replies(req, attempt)
	}
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() { redeploy(f, env) }, 10*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, sessionRequest())

	if res := result(t, env); !res.Success || res.FinalResponse != "second answer" {
		t.Fatalf("result = %+v", res)
	}
	if len(f.resolves) != 1 || len(offered) != 2 || slices.Contains(offered[1], "shell") {
		t.Fatalf("resolved %d times, tools offered %v", len(f.resolves), offered)
	}
}

// A follow-up is told of its project's new text; a history from before that rule replays without the message.
func TestAFollowUpIsToldOfItsProjectsNewText(t *testing.T) {
	for version, want := range map[workflow.Version]bool{1: true, workflow.DefaultVersion: false} {
		f := newFakeRun()
		f.llm[parentTask] = turns(calls(complete("c1", "first answer")), calls(complete("c2", "second answer")))
		env := newEnv(t, f)
		env.OnGetVersion(versionFollowUpProjectText, workflow.DefaultVersion, 1).Return(version).Once()
		env.RegisterDelayedCallback(func() {
			f.mu.Lock()
			f.cfg.ProjectInstructions = []string{"Prices are in prices.md."}
			f.mu.Unlock()
			env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage, Payload: map[string]any{"message": "and the price?"}})
		}, 10*time.Minute)
		env.ExecuteWorkflow(AgentExecutionWorkflow, sessionRequest())

		if res := result(t, env); !res.Success || res.FinalResponse != "second answer" {
			t.Fatalf("version %d: result = %+v", version, res)
		}
		told := slices.ContainsFunc(f.messages(parentTask, "system"), func(r LogRow) bool { return strings.Contains(r.Content, "Prices are in prices.md.") })
		if told != want {
			t.Errorf("version %d: told of the project's text = %v", version, told)
		}
	}
}

func TestACompletionBesideOtherCallsWaitsUntilTheModelHasSeenTheirResults(t *testing.T) {
	f := newFakeRun()
	f.tool = func(ToolCallRequest) (ToolCallResult, error) {
		return ToolCallResult{Success: false, Error: "sandbox execution cancelled"}, nil
	}
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "call-1", Name: "search", Arguments: `{"q": "x"}`}, complete("call-2", "I wrote the file")),
		calls(complete("call-3", "The write failed")),
	)
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	res := result(t, env)
	if !res.Success || res.FinalResponse != "The write failed" {
		t.Fatalf("result = %+v", res)
	}
	var refusal string
	for _, m := range f.messages(parentTask, "tool") {
		if m.ToolCallID == "call-2" {
			refusal = m.Content
		}
	}
	if !strings.Contains(refusal, "completion_beside_other_calls") {
		t.Fatalf("completion beside the failed call answered %q", refusal)
	}
}

func TestAReplyTheContentFilterStoppedIsNotTheAnswer(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(LLMCallResult{Role: "assistant", Content: "Here is half of", FinishReason: "content_filter"})
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if env.GetWorkflowError() == nil {
		t.Fatal("want the run to fail")
	}
	contains(t, f.events(parentTask), domain.EventTaskFailed)
	failed := f.eventData(parentTask, domain.EventTaskFailed)
	if msg, _ := failed[0]["message"].(string); !strings.Contains(msg, "content filter") {
		t.Fatalf("task.failed = %+v", failed[0])
	}
	if f.llmCalls[parentTask] != 1 {
		t.Fatalf("model called %d times", f.llmCalls[parentTask])
	}
}

func TestEmptyRepliesEndTheRunInsteadOfCallingTheModelUntilTheTurnLimit(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = func(LLMCallRequest, int32) (LLMCallResult, error) {
		return LLMCallResult{Role: "assistant", FinishReason: "stop"}, nil
	}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if env.GetWorkflowError() == nil {
		t.Fatal("want the run to fail")
	}
	if f.llmCalls[parentTask] != 2 {
		t.Fatalf("model called %d times, want one retry after the empty reply", f.llmCalls[parentTask])
	}
	failed := f.eventData(parentTask, domain.EventTaskFailed)
	if msg, _ := failed[0]["message"].(string); !strings.Contains(msg, "empty") {
		t.Fatalf("task.failed = %+v", failed[0])
	}
}

func TestToolResultsSinceTheLastModelCallCountTowardTheWindow(t *testing.T) {
	f := newFakeRun()
	f.cfg.Model.ContextWindow = 4096
	first := calls(ToolCall{ID: "c1", Name: "search", Arguments: `{}`})
	first.Usage = LLMUsage{PromptTokens: 1850, CompletionTokens: 20, TotalTokens: 1870}
	first.Cost = money.MustParse("0.01")
	f.llm[parentTask] = turns(first, text("done"))
	f.tool = func(ToolCallRequest) (ToolCallResult, error) {
		return ToolCallResult{Success: true, Result: strings.Repeat("found ", 2550), Source: "mcp"}, nil
	}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	if f.compacts != 1 {
		t.Fatalf("compactions = %d: a 1850-token prompt plus a ~3800-token tool result is past 75%% of a 4096 window", f.compacts)
	}
}

func TestIndependentConnectorCallsOfOneTurnRunTogether(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(
		calls(
			ToolCall{ID: "c1", Name: "search", Arguments: `{"q":"a"}`},
			ToolCall{ID: "c2", Name: "search", Arguments: `{"q":"b"}`},
			ToolCall{ID: "c3", Name: "search", Arguments: `{"q":"c"}`},
		),
		calls(complete("c4", "done")),
	)
	var mu sync.Mutex
	arrived := 0
	all := make(chan struct{})
	f.tool = func(req ToolCallRequest) (ToolCallResult, error) {
		mu.Lock()
		arrived++
		if arrived == 3 {
			close(all)
		}
		mu.Unlock()
		select {
		case <-all:
			return ToolCallResult{Success: true, Result: "found " + req.ToolCallID, Source: "mcp"}, nil
		case <-time.After(2 * time.Second):
			return ToolCallResult{Success: false, Error: "ran alone", Source: "mcp"}, nil
		}
	}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	var got []string
	for _, m := range f.messages(parentTask, "tool") {
		got = append(got, m.ToolCallID+"="+m.Content)
	}
	if strings.Join(got[:3], " ") != "c1=found c1 c2=found c2 c3=found c3" {
		t.Fatalf("tool messages = %q, want all three, in the order called", got)
	}
}

func TestACallThatFinishedBesideAStoppedOneIsAnsweredAndCharged(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(
		calls(
			ToolCall{ID: "c1", Name: "search", Arguments: `{"q":"slow"}`},
			ToolCall{ID: "c2", Name: "search", Arguments: `{"q":"sent"}`},
		),
		calls(complete("c3", "done")),
	)
	f.tool = func(req ToolCallRequest) (ToolCallResult, error) {
		if req.ToolCallID == "c1" {
			return ToolCallResult{}, temporal.NewCanceledError()
		}
		return ToolCallResult{Success: true, Result: "email sent", Source: "mcp", Cost: money.MustParse("0.5")}, nil
	}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	answers := map[string]string{}
	for _, m := range f.messages(parentTask, "tool") {
		answers[m.ToolCallID] = m.Content
	}
	if answers["c2"] != "email sent" {
		t.Fatalf("c2 answered %q, want its result: it ran", answers["c2"])
	}
	var charged bool
	for _, st := range f.statuses[parentTask] {
		if st.TotalCost != nil && st.TotalCost.Cmp(money.MustParse("0.5")) >= 0 {
			charged = true
		}
	}
	if !charged {
		t.Fatalf("c2's 0.5 never reached the run's cost: %+v", f.statuses[parentTask])
	}
}
