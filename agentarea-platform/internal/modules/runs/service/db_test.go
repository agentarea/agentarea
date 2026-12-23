package service

import (
	"context"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/schema"
)

func openDB(t *testing.T) db.Database {
	t.Helper()
	dsn := os.Getenv("AGENTAREA_DB_TEST_URL")
	if dsn == "" {
		t.Skip("AGENTAREA_DB_TEST_URL is not set")
	}
	sqlDB, err := schema.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Migrate(context.Background(), sqlDB, schema.Core()); err != nil {
		t.Fatal(err)
	}
	_ = sqlDB.Close()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(u.Port())
	pass, _ := u.User.Password()
	pools, err := db.Open(context.Background(), db.Config{
		Host: u.Hostname(), Port: port, Name: strings.TrimPrefix(u.Path, "/"), User: u.User.Username(), Password: pass,
		SSLMode: u.Query().Get("sslmode"), PoolSize: 4, PoolTimeout: 10 * time.Second,
	}, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pools.Close)
	return pools
}

// seed makes a workspace with one running task of the principal's agent.
func seed(t *testing.T, d db.Database) (Principal, string) {
	t.Helper()
	p := Principal{WorkspaceID: uuid.NewString(), UserID: "user-1", AgentID: uuid.NewString()}
	ws, err := scope.NewWorkspace(p.WorkspaceID, "")
	if err != nil {
		t.Fatal(err)
	}
	taskID := uuid.NewString()
	err = d.Write(context.Background(), ws, func(ctx context.Context, s db.Session) error {
		if _, err := s.Q().Exec(ctx, `INSERT INTO workspaces (id, name, owner_user_id, slug) VALUES ($1, 'W', 'owner', $2)`, p.WorkspaceID, "ws-"+p.WorkspaceID[:8]); err != nil {
			return err
		}
		return store.Runs{}.CreateTask(ctx, s, store.NewTask{ID: taskID, AgentID: p.AgentID, Description: "d", Status: "running", CreatedBy: p.UserID}, time.Now())
	})
	if err != nil {
		t.Fatal(err)
	}
	return p, taskID
}

func count(t *testing.T, d db.Database, p Principal, query string, args ...any) int {
	t.Helper()
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	s, release, err := d.Read(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	var n int
	if err := s.Q().QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRecordWritesEverythingOnceAndPublishesEachRow(t *testing.T) {
	d := openDB(t)
	p, taskID := seed(t, d)
	ev, audit, b := &fakeEvents{}, &fakeAudit{}, newMemBlob()
	s := New(Deps{DB: d, Blob: b, Events: ev, Audit: audit, Pricing: eurPricing{}, Log: quiet()})
	it := 1
	big := strings.Repeat("y", domain.BodyOffloadBytes+10)
	llm := uuid.NewString()
	in := RecordInput{TaskID: taskID, ExecutionID: "e1", Rows: []domain.Entry{
		{Seq: 0, EventID: uuid.NewString(), Kind: domain.KindMessage, Role: "user", Content: "hi"},
		{Seq: 1, EventID: uuid.NewString(), Kind: domain.KindMessage, Role: "assistant", Content: big},
		{Seq: 2, EventID: llm, Kind: domain.KindEvent, Name: domain.EventLLMCompleted, Iteration: &it, Meta: map[string]any{
			"task_id": taskID, "agent_id": p.AgentID, "model_id": "m1", "cost": "0.25",
			"usage": map[string]any{"usage": map[string]any{"total_tokens": 10}},
		}},
		{Seq: 3, EventID: uuid.NewString(), Kind: domain.KindEvent, Name: domain.EventToolCall, Iteration: &it, Meta: map[string]any{
			"task_id": taskID, "agent_id": p.AgentID, "tool_name": "bash", "tool_call_id": "c1", "arguments": map[string]any{"cmd": "ls"},
		}},
	}, Status: &domain.StatusUpdate{Status: "completed", Response: "done"}}
	for range 2 {
		if _, err := s.Record(context.Background(), p, in); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, d, p, `SELECT count(*) FROM task_conversation_entries WHERE task_id = $1`, taskID); n != 4 {
		t.Fatalf("%d log rows", n)
	}
	if n := count(t, d, p, `SELECT count(*) FROM cost_entries WHERE task_id = $1 AND category = 'model'`, taskID); n != 1 {
		t.Fatalf("%d model lines", n)
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE id = $1 AND status = 'completed' AND completed_at IS NOT NULL`, taskID); n != 1 {
		t.Fatal("the task was not completed")
	}
	if len(audit.lines) != 1 {
		t.Fatalf("audit %+v", audit.lines)
	}
	if len(b.m) != 1 {
		t.Fatalf("offloaded %d bodies, want the one over 64 KiB", len(b.m))
	}
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	window, err := s.window(context.Background(), ws, taskID, 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(window) != 2 || window[1].Content != big {
		t.Fatalf("window rows %d", len(window))
	}
	spent, err := s.DelegatedSpend(context.Background(), p, taskID)
	if err != nil || !spent.Equal(money.MustParse("0.25")) {
		t.Fatalf("spent %s %v", spent, err)
	}
	caps, err := s.CheckMonthlySpendCap(context.Background(), p, SpendCapInput{WorkspaceCap: dec("0.2"), LLMCaps: []api.SpendCap{{Amount: money.MustParse("0.25"), Category: "llm", OwnAgent: true}}})
	if err != nil || !caps.Exceeded || !strings.HasPrefix(caps.LLMCapMessage, "Agent monthly LLM spend cap reached (0.25") {
		t.Fatalf("caps %+v %v", caps, err)
	}
	if len(ev.submitted) == 0 || ev.submitted[0].Extensions["seq"] == "" {
		t.Fatalf("published %+v", ev.submitted)
	}
}

type fakeAgents map[string]agentsapi.Definition

func (f fakeAgents) Definition(_ context.Context, _ scope.Workspace, id string) (agentsapi.Definition, error) {
	a, ok := f[id]
	if !ok {
		return agentsapi.Definition{}, agentsapi.ErrNotFound
	}
	return a, nil
}

type fakePolicies struct {
	governanceapi.RunPolicies
	quotas []governanceapi.TaskQuota
}

func (f fakePolicies) TaskQuotas(context.Context, scope.Workspace, string) ([]governanceapi.TaskQuota, error) {
	return f.quotas, nil
}

func (fakePolicies) Delegation(_ context.Context, _ governanceapi.RunPrincipal, req governanceapi.DelegationRequest) (governanceapi.Policy, governanceapi.Snapshot, error) {
	b := req.RunBudget
	return governanceapi.Policy{Budget: &governanceapi.Budget{RunBudgetUSD: &b}}, governanceapi.Snapshot{Revision: 1}, nil
}

func TestCreateDelegationTaskStoresTheChildUnderItsParent(t *testing.T) {
	d := openDB(t)
	p, parent := seed(t, d)
	child := uuid.NewString()
	audit := &fakeAudit{}
	s := New(Deps{DB: d, Graph: everyInvoke{}, Pricing: eurPricing{}, Policies: fakePolicies{}, Log: quiet(), Audit: audit, Agents: fakeAgents{
		child: {Name: "helper", ModelID: "m1"},
	}})
	out, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: parent, TargetAgentID: child, TargetAgentName: "helper",
		Message: "Summarise the contract", RunBudget: dec("1")})
	if err != nil || out.Status != "created" || out.Policy.Budget.RunBudget.String() != "1" {
		t.Fatalf("out %+v %v", out, err)
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE id = $1 AND parent_task_id = $2 AND origin_type = 'agent' AND status = 'submitted'`, out.TaskID, parent); n != 1 {
		t.Fatal("the child task is not stored under its parent")
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE id = $1 AND description = 'Summarise the contract'`, out.TaskID); n != 1 {
		t.Fatal("the child task is not described by what it was asked to do")
	}
	if len(audit.lines) != 1 {
		t.Fatalf("audit %+v", audit.lines)
	}
	for _, l := range audit.lines {
		if l.Action != "task.create" || l.ResourceType != "task" || l.ResourceID != out.TaskID || l.ActorType != "user" || l.ActorID != p.UserID {
			t.Fatalf("audit %+v", l)
		}
	}
	missing, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: parent, TargetAgentID: uuid.NewString(), RunBudget: dec("1")})
	if err != nil || missing.Status != "failed" {
		t.Fatalf("missing agent %+v %v", missing, err)
	}
	if out.RunnerClientID != "" {
		t.Fatalf("an agent on no client reports client %q", out.RunnerClientID)
	}
}

func TestAStepIsStoredWithItsSavedTaskParametersAndCheck(t *testing.T) {
	d := openDB(t)
	p, parent := seed(t, d)
	child, def, checker := uuid.NewString(), uuid.NewString(), uuid.NewString()
	s := New(Deps{DB: d, Graph: everyInvoke{}, Pricing: eurPricing{}, Policies: fakePolicies{}, Log: quiet(), Audit: &fakeAudit{}, Agents: fakeAgents{
		child: {Name: "helper", ModelID: "m1"},
	}})
	out, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: parent, TargetAgentID: child, TargetAgentName: "helper",
		Message: "Find", RunBudget: dec("1"), Step: &api.TaskStep{Key: "facts", DefinitionID: def, Acceptance: &api.Acceptance{AgentID: checker, Repairs: 1},
			Parameters: map[string]any{"reasoning_effort": "low", "source": "mine", api.ParamMaxIterations: float64(3)}}})
	if err != nil || out.Status != "created" {
		t.Fatalf("out %+v %v", out, err)
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE id = $1 AND parent_task_id = $2 AND task_definition_id = $3
		AND parameters->>'reasoning_effort' = 'low' AND parameters->>'source' = 'agent_delegation' AND parameters->>'max_iterations' IS NULL
		AND task_metadata->'acceptance'->>'agent_id' = $4`, out.TaskID, parent, def, checker); n != 1 {
		t.Fatal("the step's task lacks its saved task, its parameters or its check")
	}
}

func TestAStepsOwnTurnLimitOnlyLowersTheTasks(t *testing.T) {
	limit := 10
	parent := api.Policy{Execution: &api.ExecutionPolicy{MaxModelTurns: &limit}}
	for n, want := range map[float64]int{3: 3, 30: 10} {
		got := stepTurns(parent, &api.TaskStep{Parameters: map[string]any{api.ParamMaxIterations: n}})
		if *got.Execution.MaxModelTurns != want {
			t.Errorf("max_iterations %v: %d turns, want %d", n, *got.Execution.MaxModelTurns, want)
		}
	}
	if limit != 10 || *parent.Execution.MaxModelTurns != 10 {
		t.Fatal("the task's own policy was changed")
	}
}

func TestCreateDelegationTaskToAnAgentOnAClientNamesItsRunner(t *testing.T) {
	d := openDB(t)
	p, parent := seed(t, d)
	child := uuid.NewString()
	s := New(Deps{DB: d, Graph: everyInvoke{}, Pricing: eurPricing{}, Policies: fakePolicies{}, Log: quiet(), Audit: &fakeAudit{}, Agents: fakeAgents{
		child: {Name: "coder", ClientID: "client-1"},
	}})
	out, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: parent, TargetAgentID: child, TargetAgentName: "coder", RunBudget: dec("1")})
	if err != nil || out.Status != "created" || out.RunnerClientID != "client-1" {
		t.Fatalf("out %+v %v", out, err)
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE id = $1 AND task_metadata->>'runner_client_id' = 'client-1'`, out.TaskID); n != 1 {
		t.Fatal("the child task does not name its runner's client")
	}
}

func TestASubtaskIsStoredWithTheTaskItWorksOn(t *testing.T) {
	d := openDB(t)
	p, parent := seed(t, d)
	child := uuid.NewString()
	s := New(Deps{DB: d, Graph: everyInvoke{}, Pricing: eurPricing{}, Policies: fakePolicies{}, Log: quiet(), Audit: &fakeAudit{}, Agents: fakeAgents{
		child: {Name: "helper", ModelID: "m1"},
	}})
	in := DelegationInput{ParentTaskID: parent, TargetAgentID: child, TargetAgentName: "helper", RunBudget: dec("1"),
		WorkspaceTaskID: parent}
	out, err := s.CreateDelegationTask(context.Background(), p, in)
	if err != nil || out.Status != "created" {
		t.Fatalf("out %+v %v", out, err)
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE id = $1 AND task_metadata->>'workspace_task_id' = $2`, out.TaskID, parent); n != 1 {
		t.Fatal("the subtask does not name the task it works on")
	}
}

func TestASubtaskActsForTheParentsEndUserWithoutItsWebhook(t *testing.T) {
	d := openDB(t)
	p, parent := seed(t, d)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	if err := d.Write(context.Background(), ws, func(ctx context.Context, s db.Session) error {
		_, err := s.Q().Exec(ctx, `UPDATE tasks SET task_metadata = '{"end_user_id": "eu-1", "app_metadata": {"company": "acme"}, "task_webhook": {"url": "https://app.example/hook", "signed": false}}' WHERE id = $1`, parent)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	child := uuid.NewString()
	s := New(Deps{DB: d, Graph: everyInvoke{}, Pricing: eurPricing{}, Policies: fakePolicies{}, Log: quiet(), Audit: &fakeAudit{}, Agents: fakeAgents{
		child: {Name: "estimator", ModelID: "m1"},
	}})
	out, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: parent, TargetAgentID: child, TargetAgentName: "estimator", RunBudget: dec("1")})
	if err != nil || out.Status != "created" {
		t.Fatalf("out %+v %v", out, err)
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE id = $1 AND task_metadata->>'end_user_id' = 'eu-1' AND task_metadata->'app_metadata'->>'company' = 'acme'`, out.TaskID); n != 1 {
		t.Fatal("the subtask does not act for the parent's end user and app metadata")
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE id = $1 AND task_metadata->'task_webhook' IS NULL`, out.TaskID); n != 1 {
		t.Fatal("the subtask carries the parent's webhook")
	}
}

func TestADelegationPastItsTaskLimitDoesNotStart(t *testing.T) {
	d := openDB(t)
	p, parent := seed(t, d)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	setMeta := func(meta string) {
		t.Helper()
		if err := d.Write(context.Background(), ws, func(ctx context.Context, s db.Session) error {
			_, err := s.Q().Exec(ctx, `UPDATE tasks SET task_metadata = $2::jsonb WHERE id = $1`, parent, meta)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	child := uuid.NewString()
	quota := governanceapi.TaskQuota{RuleID: uuid.NewString(), Per: "billingUserId", Period: "month", Plan: "plan",
		ByPlan: map[string]int64{"basic": 2}, Message: "Лимит смет исчерпан."}
	s := New(Deps{DB: d, Graph: everyInvoke{}, Pricing: eurPricing{}, Policies: fakePolicies{quotas: []governanceapi.TaskQuota{quota}}, Log: quiet(), Audit: &fakeAudit{},
		Agents: fakeAgents{child: {Name: "estimator", ModelID: "m1"}}})
	start := func(exec string) DelegationOutput {
		t.Helper()
		out, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: parent, TargetAgentID: child,
			TargetAgentName: "estimator", RunBudget: dec("1"), ExecutionID: exec})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	setMeta(`{"app_metadata": {"chatId": "c1"}}`)
	if out := start("e0"); out.Status != "failed" || !strings.Contains(out.Error, "billingUserId") {
		t.Fatalf("a start without the key the limit counts by: %+v", out)
	}
	setMeta(`{"app_metadata": {"billingUserId": "u1", "plan": "basic"}}`)
	if out := start("e1"); out.Status != "created" {
		t.Fatalf("first start %+v", out)
	}
	if out := start("e1"); out.Status != "created" {
		t.Fatalf("a retried start %+v", out)
	}
	if out := start("e2"); out.Status != "created" {
		t.Fatalf("second start %+v", out)
	}
	out := start("e3")
	if out.Status != "failed" || out.Error != "Лимит смет исчерпан." {
		t.Fatalf("a start past the limit %+v", out)
	}
	if n := count(t, d, p, `SELECT count(*) FROM task_quota_uses WHERE rule_id = $1 AND owner = 'u1'`, quota.RuleID); n != 2 {
		t.Fatalf("%d starts counted, want 2", n)
	}
	setMeta(`{"app_metadata": {"billingUserId": "u2", "plan": "basic"}}`)
	if out := start("e4"); out.Status != "created" {
		t.Fatalf("another owner's start %+v", out)
	}
	setMeta(`{"app_metadata": {"billingUserId": "u3", "plan": "gold"}}`)
	if out := start("e5"); out.Status != "failed" || !strings.Contains(out.Error, "gold") {
		t.Fatalf("a plan the limit does not know %+v", out)
	}
}

func TestAParentContinuesItsClosedSubtask(t *testing.T) {
	d := openDB(t)
	p, parent := seed(t, d)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	child, other := uuid.NewString(), uuid.NewString()
	s := New(Deps{DB: d, Graph: everyInvoke{}, Pricing: eurPricing{}, Policies: fakePolicies{}, Log: quiet(), Audit: &fakeAudit{},
		Agents: fakeAgents{child: {Name: "estimator", ModelID: "m1"}, other: {Name: "writer", ModelID: "m1"}}})
	created, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: parent, TargetAgentID: child,
		TargetAgentName: "estimator", Message: "Посчитай санузел", RunBudget: dec("1"), ExecutionID: "e1"})
	if err != nil || created.Status != "created" {
		t.Fatalf("create %+v %v", created, err)
	}
	cont := func(parentID, agentID string) ContinueOutput {
		t.Helper()
		out, err := s.ContinueDelegationTask(context.Background(), p, ContinueInput{ParentTaskID: parentID, ChildTaskID: created.TaskID,
			TargetAgentID: agentID, TargetAgentName: "estimator", RunBudget: dec("1"), ExecutionID: "e2"})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	setStatus := func(status string) {
		t.Helper()
		if err := d.Write(context.Background(), ws, func(ctx context.Context, tx db.Session) error {
			_, err := store.SetSurfaceTaskStatus(ctx, tx, created.TaskID, status, "", time.Now())
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}

	setStatus("running")
	if out := cont(parent, child); out.Status != "failed" || !strings.Contains(out.Error, "still running") {
		t.Fatalf("a running subtask %+v", out)
	}
	setStatus("completed")
	if out := cont(uuid.NewString(), child); out.Status != "failed" || !strings.Contains(out.Error, "not a task this run delegated") {
		t.Fatalf("another run's subtask %+v", out)
	}
	if out := cont(parent, other); out.Status != "failed" || !strings.Contains(out.Error, "another agent's") {
		t.Fatalf("another agent's subtask %+v", out)
	}
	const saved = "5f0e3c52-1f7c-4d55-9c39-0d6d1c0c7a11"
	if out, err := s.ContinueDelegationTask(context.Background(), p, ContinueInput{ParentTaskID: parent, ChildTaskID: created.TaskID, TargetAgentID: child,
		TargetAgentName: "estimator", RunBudget: dec("1"), ExecutionID: "e2", DefinitionID: saved}); err != nil || !strings.Contains(out.Error, "another tool") {
		t.Fatalf("a subtask that is no run of the saved task: %+v %v", out, err)
	}
	ofSaved := Task{}
	ofSaved.Provenance.TaskDefinitionID = ptr(saved)
	if definitionOf(ofSaved) != saved || definitionOf(Task{}) != "" {
		t.Fatal("a run of a saved task passes for a plain delegation")
	}
	out := cont(parent, child)
	if out.Status != "created" || out.TaskID != created.TaskID || out.Policy.Budget.RunBudget.String() != "1" || out.Resume.NextSeq == 0 {
		t.Fatalf("continue %+v", out)
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE id = $1 AND status = 'running' AND execution_id = 'e2'`, created.TaskID); n != 1 {
		t.Fatal("the continued subtask is not running under the workflow it continues in")
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE parent_task_id = $1`, parent); n != 1 {
		t.Fatalf("%d subtasks, want the one continued", n)
	}
}

func TestExecuteToolMetersItsDeclaredCostOnce(t *testing.T) {
	d := openDB(t)
	p, taskID := seed(t, d)
	tool := &fakeTool{out: ToolOutput{Success: true, Result: "ok"}}
	s := New(Deps{DB: d, Pricing: eurPricing{}, Tools: map[string]ToolCaller{"openapi": tool}, Log: quiet()})
	call := ToolCall{TaskID: taskID, ToolCallID: "c1", ToolName: "op",
		Binding: api.ToolBinding{Source: "openapi", OpenAPI: &api.OpenAPIBinding{ConnectionID: "k1", OperationID: "op"},
			Cost: &api.ToolCost{Payer: "workspace", Connector: "acme", VendorCost: money.MustParse("0.2"), VendorCurrency: "EUR"}}}
	first, err := s.ExecuteTool(context.Background(), p, call)
	if err != nil || !first.Cost.Equal(money.MustParse("0.2")) || !first.CostMetered || first.Replayed {
		t.Fatalf("first %+v %v", first, err)
	}
	second, err := s.ExecuteTool(context.Background(), p, call)
	if err != nil || !second.Replayed {
		t.Fatalf("retry %+v %v", second, err)
	}
	if n := count(t, d, p, `SELECT count(*) FROM cost_entries WHERE task_id = $1 AND category = 'service' AND subject_id = 'k1'`, taskID); n != 1 {
		t.Fatalf("%d tool lines", n)
	}
	call.Policy = api.Policy{Budget: &api.BudgetPolicy{RunBudget: dec("0.3")}}
	capped, err := s.ExecuteTool(context.Background(), p, call)
	if err != nil || capped.Out.Error != "run spend cap of 0.3 EUR would be exceeded: 0.2 EUR spent in this run, this call costs 0.2 EUR" {
		t.Fatalf("capped %+v %v", capped, err)
	}
}

func TestASubtaskLeftOpenIsClosedOnceWithItsEnd(t *testing.T) {
	d := openDB(t)
	p, parent := seed(t, d)
	child := uuid.NewString()
	ev := &fakeEvents{}
	s := New(Deps{DB: d, Graph: everyInvoke{}, Pricing: eurPricing{}, Policies: fakePolicies{}, Log: quiet(), Audit: &fakeAudit{}, Events: ev,
		Agents: fakeAgents{child: {Name: "estimator", ModelID: "m1"}}})
	subtask := func() string {
		t.Helper()
		created, err := s.CreateDelegationTask(context.Background(), p, DelegationInput{ParentTaskID: parent, TargetAgentID: child,
			TargetAgentName: "estimator", Message: "Посчитай санузел", RunBudget: dec("1"), ExecutionID: uuid.NewString()})
		if err != nil || created.Status != "created" {
			t.Fatalf("create %+v %v", created, err)
		}
		return created.TaskID
	}
	stopped := subtask()
	ev.down = true
	if closed, err := s.CloseStoppedTask(context.Background(), p, stopped, "cancelled", "The run that delegated this task was stopped."); err == nil || !closed {
		t.Fatalf("a publish that failed after the end was stored: closed %v, err %v", closed, err)
	}
	ev.down = false
	if closed, err := s.CloseStoppedTask(context.Background(), p, stopped, "cancelled", "The run that delegated this task was stopped."); err != nil || closed {
		t.Fatalf("the retry: closed %v, err %v", closed, err)
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE id = $1 AND status = 'cancelled' AND completed_at IS NOT NULL`, stopped); n != 1 {
		t.Fatal("the subtask left submitted was not stored cancelled")
	}
	if n := count(t, d, p, `SELECT count(*) FROM task_conversation_entries WHERE task_id = $1 AND kind = 'event' AND name = 'task.cancelled'`, stopped); n != 1 {
		t.Fatalf("%d task.cancelled rows, want one", n)
	}
	if len(ev.submitted) != 1 || ev.submitted[0].Type != domain.EventTaskCancelled || ev.submitted[0].Subject != stopped {
		t.Fatalf("the retry should publish the stored end once, published %+v", ev.submitted)
	}
	by, _ := ev.submitted[0].Data["cancelled_by"].(map[string]any)
	if by["type"] != "agent" || by["id"] != p.AgentID {
		t.Fatalf("cancelled_by %+v, want the delegating agent", ev.submitted[0].Data["cancelled_by"])
	}

	lost := subtask()
	if closed, err := s.CloseStoppedTask(context.Background(), p, lost, "failed", "Child workflow execution timed out"); err != nil || !closed {
		t.Fatalf("closing a lost subtask: %v %v", closed, err)
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE id = $1 AND status = 'failed' AND error = 'Child workflow execution timed out'`, lost); n != 1 {
		t.Fatal("a subtask whose run was lost is failed, not cancelled")
	}
	if last := ev.submitted[len(ev.submitted)-1]; last.Type != domain.EventTaskFailed || last.Data["cancelled_by"] != nil {
		t.Fatalf("published %+v", last)
	}
	if _, err := s.CloseStoppedTask(context.Background(), p, lost, "blocked", "x"); err == nil {
		t.Fatal("a stopped task ends cancelled or failed")
	}
}

func TestATaskStartedMeanwhileIsNotClosed(t *testing.T) {
	d := openDB(t)
	p, taskID := seed(t, d)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	ctx := context.Background()
	if err := d.Write(ctx, ws, func(ctx context.Context, tx db.Session) error {
		_, err := tx.Q().Exec(ctx, `UPDATE tasks SET status = 'pending' WHERE id = $1`, taskID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	read, _, err := loadTask(ctx, d, ws, taskID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Write(ctx, ws, func(ctx context.Context, tx db.Session) error {
		_, err := store.Runs{}.MarkLaunched(ctx, tx, taskID, "running", "task-"+taskID, time.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	ended, err := closeStopped(ctx, d, &fakeEvents{}, ws, read, stopEnd{Status: "cancelled", FailureReason: "cancelled", Reason: "Task cancelled"}, time.Now())
	if err != nil || ended {
		t.Fatalf("a task a launch started after it was read was closed: %v %v", ended, err)
	}
	if n := count(t, d, p, `SELECT count(*) FROM tasks WHERE id = $1 AND status = 'running'`, taskID); n != 1 {
		t.Fatal("the launched task lost its status")
	}
	if err := d.Write(ctx, ws, func(ctx context.Context, tx db.Session) error {
		ok, err := store.Runs{}.EndUnfinished(ctx, tx, taskID, "running", "cancelled", "Task cancelled", time.Now())
		if err == nil && !ok {
			t.Error("a running task was not ended")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.Write(ctx, ws, func(ctx context.Context, tx db.Session) error {
		ok, err := store.Runs{}.MarkLaunched(ctx, tx, taskID, "running", "task-"+taskID, time.Now())
		if err == nil && ok {
			t.Error("a launch stored a cancelled task running")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
