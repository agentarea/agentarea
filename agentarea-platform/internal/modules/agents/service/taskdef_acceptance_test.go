package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
)

type acceptanceRunner struct{ got *TaskDefRun }

func (r *acceptanceRunner) Start(_ context.Context, _ authn.Caller, run TaskDefRun) (any, error) {
	r.got = &run
	return map[string]any{"id": "t1"}, nil
}

func TestTaskDefAcceptanceIsCheckedStoredAndRun(t *testing.T) {
	ctx := context.Background()
	d, g, s, c := clientSetup(t)
	agent, checker, gone := uuid.New(), uuid.New(), uuid.New()
	for _, a := range []uuid.UUID{agent, checker} {
		clientExec(t, d, c.Workspace, `INSERT INTO agents (id, name, status, workspace_id, created_by, slug) VALUES ($1, 'A', 'active', $2, 'u', $3)`,
			a, c.Workspace.ID(), a.String())
	}
	g.mu.Lock()
	g.objects[agent.String()] = true
	g.mu.Unlock()
	runner := &acceptanceRunner{}
	x := NewTaskDefs(s, TaskDefPorts{Triggers: taskDefFakeTriggers{}, Runner: runner})
	in := TaskDefCreate{Name: "Report", Description: "Write it", AgentID: agent, Parameters: []byte(`{}`)}

	var invalid *TaskDefInvalidError
	for name, a := range map[string]*api.TaskAcceptance{
		"not an agent id":  {AgentID: "x", Repairs: 2},
		"unknown agent":    {AgentID: gone.String(), Repairs: 2},
		"too many repairs": {AgentID: checker.String(), Repairs: 6},
		"negative repairs": {AgentID: checker.String(), Repairs: -1},
	} {
		in.Acceptance = a
		if _, err := x.Create(ctx, c, in); !errors.As(err, &invalid) {
			t.Errorf("%s: %v", name, err)
		}
	}

	in.Acceptance = &api.TaskAcceptance{AgentID: checker.String(), Repairs: 0}
	if _, err := x.Create(ctx, c, in); !errors.Is(err, ErrDenied) {
		t.Fatalf("a check by an agent its author may not run: %v", err)
	}
	g.mu.Lock()
	g.objects[checker.String()] = true
	g.mu.Unlock()
	row, err := x.Create(ctx, c, in)
	if err != nil {
		t.Fatal(err)
	}
	if a, err := api.DecodeTaskAcceptance(row.Acceptance); err != nil || a == nil || a.AgentID != checker.String() || a.Repairs != 0 {
		t.Fatalf("stored acceptance = %s, %v", row.Acceptance, err)
	}
	if _, err := x.Run(ctx, c, row.ID, wirejson.Object{}, "api"); err != nil {
		t.Fatal(err)
	}
	if runner.got == nil || runner.got.Acceptance == nil || *runner.got.Acceptance != (api.TaskAcceptance{AgentID: checker.String(), Repairs: 0}) {
		t.Fatalf("run = %+v", runner.got)
	}

	if row, err = x.Update(ctx, c, row.ID, TaskDefPatch{Name: ptr("Report 2")}); err != nil || row.Acceptance == nil {
		t.Fatalf("an update that leaves the check alone: %s, %v", row.Acceptance, err)
	}
	if row, err = x.Update(ctx, c, row.ID, TaskDefPatch{Acceptance: &api.TaskAcceptance{AgentID: checker.String(), Repairs: 5}}); err != nil {
		t.Fatal(err)
	}
	if a, _ := api.DecodeTaskAcceptance(row.Acceptance); a == nil || a.Repairs != 5 {
		t.Fatalf("changed acceptance = %s", row.Acceptance)
	}
	if row, err = x.Update(ctx, c, row.ID, TaskDefPatch{ClearAcceptance: true}); err != nil || row.Acceptance != nil {
		t.Fatalf("cleared acceptance = %s, %v", row.Acceptance, err)
	}
	if _, err := x.Run(ctx, c, row.ID, wirejson.Object{}, "api"); err != nil || runner.got.Acceptance != nil {
		t.Fatalf("run without acceptance = %+v, %v", runner.got, err)
	}
}
