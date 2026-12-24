package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

func TestSelectionKeyComparesCapabilityIdentities(t *testing.T) {
	id := uuid.NewString()
	a, ok := selectionKey(map[string]any{"mcps": []any{map[string]any{"instance_id": id}}, "files": []any{"/a/./b"}})
	if !ok {
		t.Fatal("refused")
	}
	b, _ := selectionKey(map[string]any{"mcp": []any{id}, "files": []any{"a/b"}})
	if a != b {
		t.Fatalf("%q != %q", a, b)
	}
	// connections is the selection's name now; mcps is read as it.
	if c, _ := selectionKey(map[string]any{"connections": []any{map[string]any{"id": id}}, "files": []any{"a/b"}}); c != a {
		t.Fatalf("connections %q != mcps %q", c, a)
	}
	narrow := func(tools ...any) string {
		k, _ := selectionKey(map[string]any{"connections": []any{map[string]any{"id": id, "allowed_tools": tools}}, "files": []any{"a/b"}})
		return k
	}
	if narrow("x", "y") == a || narrow("x", "y") != narrow("y", "x") || narrow("x") == narrow("y") {
		t.Fatal("a run joins one that may call other tools of the same connection")
	}
	if _, ok := selectionKey(map[string]any{"skills": []any{"not-a-uuid"}}); ok {
		t.Fatal("a malformed skill id must refuse routing")
	}
	if _, ok := selectionKey(map[string]any{"files": []any{"../x"}}); ok {
		t.Fatal("an escaping path must refuse routing")
	}
}

func TestReconstructAppendsTheMissingTurns(t *testing.T) {
	empty := reconstruct(nil, "do it", "done")
	if len(empty.appended) != 2 || empty.appended[0].Role != "user" || empty.appended[1].Role != "assistant" {
		t.Fatalf("appended %+v", empty.appended)
	}
	if empty.nextSeq != 2 || empty.iteration != 1 || !empty.systemMissing {
		t.Fatalf("%+v", empty)
	}
	log := []store.OutlineEntry{
		{Seq: 0, Kind: "message", Role: "system"}, {Seq: 1, Kind: "message", Role: "user"},
		{Seq: 2, Kind: "message", Role: "assistant", ToolCalls: 2}, {Seq: 3, Kind: "message", Role: "tool"},
		{Seq: 4, Kind: "message", Role: "assistant"}, {Seq: 5, Kind: "event"},
	}
	got := reconstruct(log, "q", "final")
	if len(got.appended) != 0 || got.nextSeq != 6 || got.iteration != 2 || got.toolCalls != 2 || got.systemMissing {
		t.Fatalf("%+v", got)
	}
}

func TestDedupeNameNumbersRepeats(t *testing.T) {
	used := map[string]bool{"a.txt": true, "a-1.txt": true}
	if got := dedupeName("a.txt", used); got != "a-2.txt" {
		t.Fatal(got)
	}
}

func TestLiveSandboxPathRefusesEscapes(t *testing.T) {
	for _, bad := range []string{"/etc", "a/../b", "./a", "a\\b", ""} {
		if _, err := liveSandboxPath(bad, false); err == nil {
			t.Fatalf("%q admitted", bad)
		}
	}
	if p, err := liveSandboxPath("a//b/", false); err != nil || p != "a/b" {
		t.Fatalf("%q %v", p, err)
	}
	if p, err := liveSandboxPath("", true); err != nil || p != "" {
		t.Fatalf("%q %v", p, err)
	}
}

func TestCapRefusalNamesTheCap(t *testing.T) {
	ws, _ := scope.NewWorkspace(uuid.NewString(), "")
	r := capRefusal(ws, money.MustParse("12.5"), money.MustParse("10"), "EUR", "agent-1", true)
	if r.Detail != "Agent monthly LLM spend cap reached (12.5 EUR/10 EUR)" || r.Status != http.StatusPaymentRequired {
		t.Fatalf("%+v", r)
	}
	if v, _ := r.Extra.Get("cap_usd"); v != 10.0 {
		t.Fatalf("cap_usd %v", v)
	}
}

// ceilingRefusal is what the resolver says of an agent cap above the workspace's.
const ceilingRefusal = "agent policy: max_tool_calls_per_turn 20 exceeds the workspace ceiling 10"

type taskPolicies struct {
	refuse bool
	got    []governanceapi.TaskRequest
}

func (f *taskPolicies) Resolve(context.Context, governanceapi.RunPrincipal, *governanceapi.Policy) (governanceapi.Policy, error) {
	return governanceapi.Policy{}, nil
}

func (f *taskPolicies) Delegation(context.Context, governanceapi.RunPrincipal, governanceapi.DelegationRequest) (governanceapi.Policy, governanceapi.Snapshot, error) {
	return governanceapi.Policy{}, governanceapi.Snapshot{}, nil
}

func (f *taskPolicies) Task(_ context.Context, _ governanceapi.RunPrincipal, req governanceapi.TaskRequest) (governanceapi.Policy, governanceapi.Snapshot, error) {
	f.got = append(f.got, req)
	if f.refuse {
		return governanceapi.Policy{}, governanceapi.Snapshot{}, &governanceapi.ValidationError{Message: ceilingRefusal}
	}
	return governanceapi.Policy{}, governanceapi.Snapshot{Revision: 1, ResolvedAt: fixedNow()}, nil
}

func (f *taskPolicies) TaskQuotas(context.Context, scope.Workspace, string) ([]governanceapi.TaskQuota, error) {
	return nil, nil
}

type fakeLauncher struct {
	fail     error
	launched []store.StoredTask
	resumed  []ResumeSpec
}

func (f *fakeLauncher) Launch(_ context.Context, _ string, t store.StoredTask) (Launched, error) {
	if f.fail != nil {
		return Launched{}, f.fail
	}
	f.launched = append(f.launched, t)
	return Launched{ExecutionID: "task-" + t.ID}, nil
}

func (f *fakeLauncher) Resume(_ context.Context, _ string, _ store.StoredTask, r ResumeSpec) error {
	f.resumed = append(f.resumed, r)
	return nil
}

type fakeDefinitions map[string]agentsapi.Definition

func (f fakeDefinitions) Definition(_ context.Context, _ scope.Workspace, id string) (agentsapi.Definition, error) {
	d, ok := f[id]
	if !ok {
		return d, agentsapi.ErrNotFound
	}
	return d, nil
}

type definedAgents struct {
	agentsapi.Lookup
	defs fakeDefinitions
}

func (d definedAgents) AgentExists(_ context.Context, _ scope.Workspace, id string) (bool, error) {
	_, ok := d.defs[id]
	return ok, nil
}

type closedExecutor struct {
	fakeExecutor
	signals int
}

func (c *closedExecutor) Status(context.Context, string) (durable.Result, error) {
	return durable.Result{Status: durable.StatusFailed}, nil
}

func (c *closedExecutor) Signal(context.Context, string, string, ...any) error {
	c.signals++
	return nil
}

func createSurface(t *testing.T) (*Surface, Principal, *taskPolicies, *fakeLauncher, *closedExecutor, context.Context) {
	t.Helper()
	d := openDB(t)
	p, _ := seed(t, d)
	pol, l, x := &taskPolicies{}, &fakeLauncher{}, &closedExecutor{}
	defs := fakeDefinitions{p.AgentID: {ID: p.AgentID, Name: "Bot", ModelID: uuid.NewString()}}
	s := NewSurface(SurfaceDeps{
		DB: d, Executor: x, Log: quiet(), Now: fixedNow, Currency: func() string { return "EUR" },
		Policies: pol, Launcher: l, Resumer: l, Audit: &fakeAudit{},
		Definitions: defs, Agents: definedAgents{defs: defs},
		Permissions: func(context.Context, authn.Caller, string, string, string) error { return nil },
	})
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "ws")
	ctx := authn.WithCaller(context.Background(), authn.Caller{Principal: authn.Principal{UserID: p.UserID}, Workspace: ws})
	return s, p, pol, l, x, ctx
}

func TestCreateStoresTheSnapshotAndLaunches(t *testing.T) {
	s, p, pol, l, _, ctx := createSurface(t)
	turns := int64(3)
	got, err := s.Create(ctx, CreateRequest{
		AgentID: p.AgentID, Description: "go", ExecutionTurns: &turns,
		Parameters: map[string]any{"max_iterations": 5, "k": "v"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Task.Status != "running" || got.AgentName != "Bot" || len(l.launched) != 1 {
		t.Fatalf("%+v launched %d", got.Task, len(l.launched))
	}
	if pol.got[0].MaxIterations != 5 || *pol.got[0].ExecutionTurns != 3 {
		t.Fatalf("policy request %+v", pol.got[0])
	}
	if _, kept := got.Task.Parameters.Get("max_iterations"); kept {
		t.Fatal("max_iterations must leave the parameters")
	}
	snap, _ := got.Task.Metadata.Get("governance_snapshot")
	if snap == nil {
		t.Fatal("no governance snapshot")
	}
	if v, _ := got.Task.Metadata.Get("created_via"); v != "api" {
		t.Fatalf("created_via %v", v)
	}
	if got.Task.Provenance.OriginType == nil || *got.Task.Provenance.OriginType != "user" {
		t.Fatalf("provenance %+v", got.Task.Provenance)
	}
}

func TestCreateAuditsTheTask(t *testing.T) {
	s, p, _, _, _, ctx := createSurface(t)
	c, _ := authn.CallerFrom(ctx)
	c.Credential = &authn.Credential{Kind: authn.KindAPIKey, KeyID: "k1", Surface: authn.SurfaceAPI}
	got, err := s.Create(authn.WithCaller(context.Background(), c), CreateRequest{AgentID: p.AgentID, Description: "go"})
	if err != nil {
		t.Fatal(err)
	}
	lines := s.d.Audit.(*fakeAudit).lines
	if len(lines) != 1 {
		t.Fatalf("audit %+v", lines)
	}
	for _, l := range lines {
		if l.Action != "task.create" || l.ResourceType != "task" || l.ResourceID != got.Task.ID ||
			l.ActorType != "user" || l.ActorID != p.UserID {
			t.Fatalf("audit %+v", l)
		}
		if l.Metadata["credential"] != "api_key" || l.Metadata["surface"] != "api" || l.Metadata["api_key_id"] != "k1" {
			t.Fatalf("metadata %v", l.Metadata)
		}
	}
}

func TestSubmitAuditsTheTaskForItsOwner(t *testing.T) {
	s, p, _, _, _, ctx := createSurface(t)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	out, err := s.Submit(ctx, ws, api.TaskRequest{AgentID: p.AgentID, Description: "hi", UserID: p.UserID})
	if err != nil {
		t.Fatal(err)
	}
	lines := s.d.Audit.(*fakeAudit).lines
	if len(lines) != 1 {
		t.Fatalf("audit %+v", lines)
	}
	for _, l := range lines {
		if l.Action != "task.create" || l.ResourceID != out.TaskID || l.ActorID != p.UserID || len(l.Metadata) != 0 {
			t.Fatalf("audit %+v", l)
		}
	}
}

func TestRefusedCreateIsNotAudited(t *testing.T) {
	s, p, pol, _, _, ctx := createSurface(t)
	pol.refuse = true
	if _, err := s.Create(ctx, CreateRequest{AgentID: p.AgentID, Description: "go"}); err == nil {
		t.Fatal("policy refusal accepted")
	}
	if n := len(s.d.Audit.(*fakeAudit).lines); n != 0 {
		t.Fatalf("audit lines %d", n)
	}
}

func TestAPolicyRefusalAnswersAndLogsItsReason(t *testing.T) {
	var logged bytes.Buffer
	s := NewSurface(SurfaceDeps{Log: slog.New(slog.NewTextHandler(&logged, nil)), Now: fixedNow, Policies: &taskPolicies{refuse: true}, Audit: &fakeAudit{}})
	ws, _ := scope.NewWorkspace(uuid.NewString(), "ws")
	want := "Task policy rejected: " + ceilingRefusal

	err := s.start(context.Background(), ws, runSpec{TaskID: uuid.NewString(), AgentID: "agent-1", UserID: "u", Parameters: map[string]any{}})
	var r *Refusal
	if !errors.As(err, &r) || r.Status != http.StatusUnprocessableEntity || r.Detail != want || r.Type != "policy_validation_error" ||
		!errors.Is(err, api.ErrTaskPolicyRejected) {
		t.Fatalf("start: %v", err)
	}
	if he := r.HTTP(); he.Detail != want {
		t.Fatalf("sync and schedule answer %q", he.Detail)
	}

	err = s.refreshGovernance(context.Background(), ws, Task{ID: uuid.NewString(), AgentID: "agent-1"})
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != http.StatusUnprocessableEntity || he.Detail != want {
		t.Fatalf("resume: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(logged.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("log %q", logged.String())
	}
	for _, l := range lines {
		for _, part := range []string{"level=WARN", "workspace_id=" + ws.ID(), "agent_id=agent-1", "reason=\"" + ceilingRefusal + "\""} {
			if !strings.Contains(l, part) {
				t.Errorf("log line %q lacks %q", l, part)
			}
		}
	}
}

func TestAContinuationPastACeilingSaysWhich(t *testing.T) {
	s, p, pol, _, _, ctx := createSurface(t)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	taskID := uuid.NewString()
	effective := map[string]any{
		"budget":    map[string]any{"run_budget_usd": "1.00"},
		"tokens":    map[string]any{"max_tokens": 1000, "max_tokens_per_call": 100},
		"execution": map[string]any{"max_model_turns": 3, "max_tool_calls_per_turn": 2, "max_tool_calls_total": 5},
	}
	if err := s.d.DB.Write(ctx, ws, func(ctx context.Context, tx db.Session) error {
		return store.Runs{}.CreateTask(ctx, tx, store.NewTask{ID: taskID, AgentID: p.AgentID, Description: "d", Status: "waiting_for_continuation",
			ExecutionID: "task-" + taskID, CreatedBy: p.UserID,
			Metadata: map[string]any{"failure_reason": "iteration_limit", "governance_snapshot": map[string]any{"effective_policy": effective}}}, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	pol.refuse = true
	_, err := s.ContinueExecution(ctx, taskID, Continuation{Iterations: 1})
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != http.StatusConflict || he.Detail != "Continuation was not accepted: "+ceilingRefusal {
		t.Fatalf("continue: %v", err)
	}
	if reason, _ := he.Extensions.Get("reason"); reason != "policy_ceiling" {
		t.Fatalf("reason %v", reason)
	}
}

func TestCreateRefusals(t *testing.T) {
	s, p, pol, l, _, ctx := createSurface(t)
	var r *Refusal

	pol.refuse = true
	_, err := s.Create(ctx, CreateRequest{AgentID: p.AgentID, Description: "go"})
	if !errors.As(err, &r) || r.Status != http.StatusUnprocessableEntity || !errors.Is(err, api.ErrTaskPolicyRejected) {
		t.Fatalf("policy: %v", err)
	}
	pol.refuse = false

	_, err = s.Create(ctx, CreateRequest{AgentID: uuid.NewString(), Description: "go"})
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != http.StatusNotFound {
		t.Fatalf("unknown agent: %v", err)
	}

	_, err = s.Create(ctx, CreateRequest{AgentID: p.AgentID, Description: "go", EndUserID: ptr("eu")})
	if !errors.As(err, &he) || he.Status != http.StatusForbidden {
		t.Fatalf("session caller with end_user_id: %v", err)
	}
	_, err = s.Create(ctx, CreateRequest{AgentID: p.AgentID, Description: "go", ConnectionAccounts: []string{uuid.NewString()}})
	if !errors.As(err, &he) || he.Status != http.StatusForbidden {
		t.Fatalf("session caller with connection_accounts: %v", err)
	}

	l.fail = errors.New("temporal down")
	_, err = s.Create(ctx, CreateRequest{AgentID: p.AgentID, Description: "go"})
	if !errors.As(err, &r) || r.Status != http.StatusServiceUnavailable || r.Detail != "Task dispatch failed" {
		t.Fatalf("dispatch: %v", err)
	}
	failed := count(t, s.d.DB, p, `SELECT count(*) FROM tasks WHERE status = 'failed' AND error = 'Task dispatch failed' AND workspace_id = $1`, p.WorkspaceID)
	if failed != 1 {
		t.Fatalf("failed tasks %d", failed)
	}
}

func ptr(s string) *string { return &s }

func TestSubmitRoutesASessionFollowUpIntoItsLiveTask(t *testing.T) {
	s, p, _, l, x, ctx := createSurface(t)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	params := map[string]any{"trigger_id": "trg", "session": map[string]any{"continue": true, "key": "chat-1"}}
	first, err := s.Submit(ctx, ws, api.TaskRequest{AgentID: p.AgentID, Description: "hi", Parameters: params, UserID: p.UserID})
	if err != nil || first.Routed {
		t.Fatalf("%+v %v", first, err)
	}
	next, err := s.Submit(ctx, ws, api.TaskRequest{AgentID: p.AgentID, Description: "again", Parameters: params, UserID: p.UserID})
	if err != nil || !next.Routed || next.TaskID != first.TaskID || x.signals != 1 || len(l.launched) != 1 {
		t.Fatalf("%+v %v signals %d", next, err, x.signals)
	}
	other, err := s.Submit(ctx, ws, api.TaskRequest{AgentID: p.AgentID, Description: "x", Parameters: params, UserID: "someone-else"})
	if err != nil || other.Routed {
		t.Fatalf("another user's follow-up joined the task: %+v %v", other, err)
	}
}

func TestRetryContinuesAFailedRunFromItsLog(t *testing.T) {
	s, p, _, l, _, ctx := createSurface(t)
	got, err := s.Create(ctx, CreateRequest{AgentID: p.AgentID, Description: "go"})
	if err != nil {
		t.Fatal(err)
	}
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	if err := s.d.DB.Write(ctx, ws, func(ctx context.Context, tx db.Session) error {
		_, err := store.SetSurfaceTaskStatus(ctx, tx, got.Task.ID, "failed", "boom", time.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Retry(ctx, p.AgentID, got.Task.ID); err != nil {
		t.Fatal(err)
	}
	if len(l.resumed) != 1 || !l.resumed[0].Retry || l.resumed[0].NextSeq != 1 || l.resumed[0].Message != nil {
		t.Fatalf("resume %+v", l.resumed)
	}
	if n := count(t, s.d.DB, p, `SELECT count(*) FROM task_conversation_entries WHERE role = 'user' AND workspace_id = $1`, p.WorkspaceID); n != 1 {
		t.Fatalf("rebuilt user turns %d", n)
	}
	if n := count(t, s.d.DB, p, `SELECT count(*) FROM tasks WHERE status = 'running' AND id = '`+got.Task.ID+`'`); n != 1 {
		t.Fatal("retried task is not running")
	}
	if _, err := s.Retry(ctx, p.AgentID, got.Task.ID); err == nil {
		t.Fatal("a running task was retried")
	}
}

func TestStartDefinitionStoresProvenanceAndMergedParameters(t *testing.T) {
	s, p, _, l, _, ctx := createSurface(t)
	c, _ := authn.CallerFrom(ctx)
	defID := uuid.NewString()
	body, err := s.StartDefinition(ctx, c, api.DefinitionRun{
		DefinitionID: defID, AgentID: p.AgentID, Description: "from def",
		Parameters: map[string]any{"a": 1, "b": "x"}, CreatedVia: "mcp",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(l.launched) != 1 {
		t.Fatalf("launched %d", len(l.launched))
	}
	id, _ := body.Get("id")
	tk, ok, err := s.loadTask(ctx, c.Workspace, id.(string))
	if err != nil || !ok {
		t.Fatalf("load %v %v", ok, err)
	}
	if v, _ := tk.Metadata.Get("created_via"); v != "mcp" {
		t.Fatalf("created_via %v", v)
	}
	if tk.Provenance.TaskDefinitionID == nil || *tk.Provenance.TaskDefinitionID != defID {
		t.Fatalf("provenance %+v", tk.Provenance)
	}
	if v, _ := tk.Parameters.Get("b"); v != "x" {
		t.Fatalf("parameters %+v", tk.Parameters)
	}
	if _, err := s.StartDefinition(ctx, c, api.DefinitionRun{DefinitionID: defID, AgentID: uuid.NewString()}); err == nil {
		t.Fatal("an unknown agent must refuse")
	}
}

func TestStartDefinitionCarriesTheAcceptanceInMetadata(t *testing.T) {
	s, p, _, _, _, ctx := createSurface(t)
	c, _ := authn.CallerFrom(ctx)
	checker := uuid.NewString()
	start := func(acceptance *api.Acceptance) wirejson.Object {
		body, err := s.StartDefinition(ctx, c, api.DefinitionRun{
			DefinitionID: uuid.NewString(), AgentID: p.AgentID, Description: "from def", CreatedVia: "api", Acceptance: acceptance,
		})
		if err != nil {
			t.Fatal(err)
		}
		id, _ := body.Get("id")
		tk, ok, err := s.loadTask(ctx, c.Workspace, id.(string))
		if err != nil || !ok {
			t.Fatalf("load %v %v", ok, err)
		}
		return tk.Metadata
	}
	got, ok := start(&api.Acceptance{AgentID: checker, Repairs: 3}).Get(api.AcceptanceMetadataKey)
	if !ok {
		t.Fatal("the run carries no acceptance")
	}
	raw, err := wirejson.Marshal(got, wirejson.Dumps)
	if err != nil || string(raw) != `{"agent_id": "`+checker+`", "repairs": 3}` {
		t.Fatalf("acceptance = %s, %v", raw, err)
	}
	if _, ok := start(nil).Get(api.AcceptanceMetadataKey); ok {
		t.Fatal("a definition without acceptance gave its run one")
	}
}

func TestSubmitCarriesTheAcceptanceInMetadata(t *testing.T) {
	s, p, _, _, _, ctx := createSurface(t)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	checker := uuid.NewString()
	out, err := s.Submit(ctx, ws, api.TaskRequest{AgentID: p.AgentID, Description: "hi", UserID: p.UserID,
		Metadata: map[string]any{"created_via": "trigger"}, Acceptance: &api.Acceptance{AgentID: checker, Repairs: 0}})
	if err != nil {
		t.Fatal(err)
	}
	tk, ok, err := s.loadTask(ctx, ws, out.TaskID)
	if err != nil || !ok {
		t.Fatalf("load %v %v", ok, err)
	}
	got, _ := tk.Metadata.Get(api.AcceptanceMetadataKey)
	raw, err := wirejson.Marshal(got, wirejson.Dumps)
	if err != nil || string(raw) != `{"agent_id": "`+checker+`", "repairs": 0}` {
		t.Fatalf("acceptance = %s, %v", raw, err)
	}
	if v, _ := tk.Metadata.Get("created_via"); v != "trigger" {
		t.Fatalf("created_via %v", v)
	}
}

func TestARunCarriesItsStepsInMetadata(t *testing.T) {
	s, p, _, _, _, ctx := createSurface(t)
	c, _ := authn.CallerFrom(ctx)
	steps := []api.TaskStep{{Key: "facts", Ask: "Find", AgentID: "a1", Parameters: map[string]any{"n": "1"}},
		{Key: "text", Ask: "Write", After: []string{"facts"}, Acceptance: &api.Acceptance{AgentID: "a2", Repairs: 1}}}
	body, err := s.StartDefinition(ctx, c, api.DefinitionRun{DefinitionID: uuid.NewString(), AgentID: p.AgentID, Description: "Join", CreatedVia: "api", Steps: steps})
	if err != nil {
		t.Fatal(err)
	}
	started, _ := body.Get("id")
	out, err := s.Submit(ctx, c.Workspace, api.TaskRequest{AgentID: p.AgentID, Description: "Join", UserID: p.UserID, Steps: steps})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{started.(string), out.TaskID} {
		var stored store.StoredTask
		if err := s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, tx db.Session) (err error) {
			stored, err = store.Runs{}.TaskToLaunch(ctx, tx, id)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if got, err := api.StepsOf(stored.Metadata); err != nil || !reflect.DeepEqual(got, steps) {
			t.Fatalf("steps = %+v, %v", got, err)
		}
	}
}

func TestATaskStartsWithStepsWithoutBeingSaved(t *testing.T) {
	s, p, _, _, _, ctx := createSurface(t)
	c, _ := authn.CallerFrom(ctx)
	steps := []api.TaskStep{{Key: "facts", Name: "facts", Ask: "Find", AgentID: "a1"}}
	raw := json.RawMessage(`[{"key":"facts"}]`)
	refusal := error(nil)
	s.d.Steps = func(_ context.Context, got authn.Caller, in json.RawMessage) ([]api.TaskStep, error) {
		if got.UserID != c.UserID || string(in) != string(raw) {
			t.Errorf("asked for %s by %s", in, got.UserID)
		}
		return steps, refusal
	}
	created, err := s.Create(ctx, CreateRequest{AgentID: p.AgentID, Description: "Join", Steps: raw})
	if err != nil {
		t.Fatal(err)
	}
	started, err := s.PlatformRuns().Start(ctx, c, api.RunStart{AgentID: p.AgentID, Description: "Join", Steps: raw})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{created.Task.ID, started.RunID} {
		var stored store.StoredTask
		if err := s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, tx db.Session) (err error) {
			stored, err = store.Runs{}.TaskToLaunch(ctx, tx, id)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if got, err := api.StepsOf(stored.Metadata); err != nil || !reflect.DeepEqual(got, steps) {
			t.Fatalf("steps = %+v, %v", got, err)
		}
	}
	refusal = authz.ErrDenied
	if _, err := s.Create(ctx, CreateRequest{AgentID: p.AgentID, Description: "Join", Steps: raw}); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("steps the caller may not run: %v", err)
	}
	if _, err := s.PlatformRuns().Start(ctx, c, api.RunStart{AgentID: p.AgentID, Description: "Join", Steps: raw}); err == nil || err.Error() != "Permission denied" {
		t.Fatalf("steps the caller may not run: %v", err)
	}
}

func TestTheTaskWebhookKeepsTheEventsItSubscribedTo(t *testing.T) {
	s := NewSurface(SurfaceDeps{WebhookURL: func(context.Context, string) error { return nil }})
	c := authn.Caller{Credential: &authn.Credential{Kind: authn.KindAPIKey}}
	got, err := s.trustedMetadata(context.Background(), c, CreateRequest{
		Webhook: &Webhook{URL: "https://x.test/hook", Events: []string{"delegation.completed", "task.completed"}}})
	want := map[string]any{"url": "https://x.test/hook", "signed": false, "events": []any{"delegation.completed", "task.completed"}}
	if err != nil || !reflect.DeepEqual(got[webhookKey], want) {
		t.Fatalf("task webhook = %v, %v", got[webhookKey], err)
	}
	got, err = s.trustedMetadata(context.Background(), c, CreateRequest{Webhook: &Webhook{URL: "https://x.test/hook"}})
	if err != nil || !reflect.DeepEqual(got[webhookKey], map[string]any{"url": "https://x.test/hook", "signed": false}) {
		t.Fatalf("a webhook that names no events = %v, %v", got[webhookKey], err)
	}
	for _, events := range [][]string{{"llm.call.chunk"}, {}} {
		_, err = s.trustedMetadata(context.Background(), c, CreateRequest{Webhook: &Webhook{URL: "https://x.test/hook", Events: events}})
		var he *httpx.Error
		if !errors.As(err, &he) || he.Status != http.StatusUnprocessableEntity || !strings.Contains(err.Error(), "webhook.events") {
			t.Fatalf("events %v = %v", events, err)
		}
	}
}
