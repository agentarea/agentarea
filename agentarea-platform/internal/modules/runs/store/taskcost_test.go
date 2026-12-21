package store

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

func childTask(t *testing.T, s db.Session, parent string) string {
	t.Helper()
	id := uuid.NewString()
	if err := (Runs{}).CreateTask(context.Background(), s, NewTask{
		ID: id, AgentID: uuid.NewString(), Description: "d", Status: "completed", CreatedBy: "user-1",
		OriginType: "agent", ParentTaskID: parent,
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	return id
}

type costRow struct {
	task, subjectType, name, payer, amount, currency, evidence string
	supersedes                                                 *string
}

func insertCost(t *testing.T, pool *pgxpool.Pool, s db.Session, r costRow) string {
	t.Helper()
	id := uuid.NewString()
	category := "model"
	if r.subjectType == "tool" {
		category = "service"
	}
	if r.evidence == "" {
		r.evidence = "{}"
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO cost_entries (id, workspace_id, created_by, event_id, category, task_id, subject_type, subject_name,
		    amount, currency, source, evidence, occurred_at, payer, supersedes_id)
		VALUES ($1, $2, 'user-1', $3, $4, $5, $6, $7, $8::numeric, $9, 'token_pricing', $10::jsonb, now(), $11, $12)`,
		id, s.Workspace().ID(), uuid.NewString(), category, r.task, r.subjectType, r.name,
		r.amount, r.currency, r.evidence, r.payer, r.supersedes); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTaskCostGroupsLinesByOwnTaskAndDirectSubtask(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	s := workspace(t, pool)
	root := newTask(t, s).ID
	child := childTask(t, s, root)
	grandchild := childTask(t, s, child)

	estimate := insertCost(t, pool, s, costRow{task: root, subjectType: "model_instance", name: "m1", payer: "platform", amount: "1.00", currency: "RUB"})
	insertCost(t, pool, s, costRow{task: root, subjectType: "model_instance", name: "m1", payer: "platform", amount: "1.20", currency: "RUB",
		evidence: `{"model": "gpt-x", "total_tokens": 100}`, supersedes: &estimate})
	insertCost(t, pool, s, costRow{task: root, subjectType: "model_instance", name: "m1", payer: "platform", amount: "0.80", currency: "RUB",
		evidence: `{"model": "gpt-x", "total_tokens": 50}`})
	insertCost(t, pool, s, costRow{task: root, subjectType: "model_instance", name: "m1", payer: "workspace", amount: "0.30", currency: "RUB",
		evidence: `{"model": "gpt-x", "total_tokens": "n/a"}`})
	insertCost(t, pool, s, costRow{task: root, subjectType: "tool", name: "search", payer: "platform", amount: "0.50", currency: "RUB"})
	insertCost(t, pool, s, costRow{task: root, subjectType: "tool", name: "search", payer: "platform", amount: "9.99", currency: "USD"})
	insertCost(t, pool, s, costRow{task: child, subjectType: "model_instance", name: "m2", payer: "platform", amount: "2.00", currency: "RUB"})
	insertCost(t, pool, s, costRow{task: grandchild, subjectType: "tool", name: "t2", payer: "platform", amount: "0.25", currency: "RUB"})

	lines, err := Runs{}.TaskCost(ctx, s, root, "RUB")
	if err != nil {
		t.Fatal(err)
	}
	want := []CostLine{
		{Branch: root, Kind: "model", Name: "gpt-x", Payer: "platform", Calls: 2, Tokens: 150, Amount: "2.00"},
		{Branch: root, Kind: "tool", Name: "search", Payer: "platform", Calls: 1, Amount: "0.50"},
		{Branch: root, Kind: "model", Name: "gpt-x", Payer: "workspace", Calls: 1, Amount: "0.30"},
		{Branch: child, Kind: "model", Name: "m2", Payer: "platform", Calls: 1, Amount: "2.00"},
		{Branch: child, Kind: "tool", Name: "t2", Payer: "platform", Calls: 1, Amount: "0.25"},
	}
	if len(lines) != len(want) {
		t.Fatalf("lines %+v, want %+v", lines, want)
	}
	for _, w := range want {
		found := false
		for _, l := range lines {
			if l.Branch == w.Branch && l.Kind == w.Kind && l.Name == w.Name && l.Payer == w.Payer &&
				l.Calls == w.Calls && l.Tokens == w.Tokens && money.MustParse(l.Amount).Equal(money.MustParse(w.Amount)) {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing %+v in %+v", w, lines)
		}
	}

	children, err := Runs{}.TaskChildren(ctx, s, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(children) != 1 || children[0].ID != child || children[0].Status != "completed" || children[0].AgentID == "" {
		t.Fatalf("children %+v", children)
	}

	other := workspace(t, pool)
	if lines, err := (Runs{}).TaskCost(ctx, other, root, "RUB"); err != nil || len(lines) != 0 {
		t.Fatalf("another workspace reads the cost: %+v, %v", lines, err)
	}
}

func insertToolResult(t *testing.T, s db.Session, task TaskRef, seq int64, tool, server, instance string, success bool) {
	t.Helper()
	meta := map[string]any{"tool_name": tool, "success": success}
	if server != "" {
		meta["server_name"], meta["server_instance_id"] = server, instance
	}
	row := domain.Entry{Seq: seq, EventID: uuid.NewString(), Kind: domain.KindEvent, Name: domain.EventToolResult, Meta: meta}
	if err := (Runs{}).InsertEntry(context.Background(), s, task, row, "user-1"); err != nil {
		t.Fatal(err)
	}
}

func TestTaskToolCallsCountsEveryCallPerBranchFreeOrNot(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	s := workspace(t, pool)
	task := newTask(t, s)
	root := task.ID
	child := childTask(t, s, root)
	grandchild := childTask(t, s, child)
	instance := uuid.NewString()

	insertToolResult(t, s, task, 0, "shell", "", "", true)
	insertToolResult(t, s, task, 1, "shell", "", "", false)
	insertToolResult(t, s, task, 2, "search", "Search", instance, true)
	insertToolResult(t, s, TaskRef{ID: grandchild}, 0, "fetch", "", "", true)

	calls, err := Runs{}.TaskToolCalls(ctx, s, root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[ToolCalls]bool{
		{Branch: root, Tool: "shell", Calls: 2, Failed: 1}:                                            true,
		{Branch: root, Tool: "search", Server: "Search", ConnectionID: instance, Calls: 1, Failed: 0}: true,
		{Branch: child, Tool: "fetch", Calls: 1, Failed: 0}:                                           true,
	}
	if len(calls) != len(want) {
		t.Fatalf("calls %+v", calls)
	}
	for _, c := range calls {
		if !want[c] {
			t.Fatalf("unexpected %+v in %+v", c, calls)
		}
	}
	if calls, err := (Runs{}).TaskToolCalls(ctx, workspace(t, pool), root); err != nil || len(calls) != 0 {
		t.Fatalf("another workspace reads the calls: %+v, %v", calls, err)
	}
}

func TestTaskPageCanLeaveSubtasksOut(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	s := workspace(t, pool)
	root := newTask(t, s).ID
	child := childTask(t, s, root)
	page := func(topLevel bool) map[string]bool {
		rows, err := New(s.Q()).SurfaceTaskPage(ctx, SurfaceTaskPageParams{
			WorkspaceID: s.Workspace().ID(), Statuses: []string{}, SearchAgentIds: []uuid.UUID{}, MaxRows: 50, TopLevel: topLevel,
		})
		if err != nil {
			t.Fatal(err)
		}
		ids := map[string]bool{}
		for _, r := range rows {
			ids[r.ID.String()] = true
		}
		return ids
	}
	if all := page(false); !all[root] || !all[child] {
		t.Fatalf("all tasks %v", all)
	}
	if top := page(true); !top[root] || top[child] {
		t.Fatalf("top-level tasks %v", top)
	}
}
