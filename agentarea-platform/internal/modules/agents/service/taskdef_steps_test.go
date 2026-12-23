package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
)

func TestTaskDefStepsAreCheckedStoredAndRun(t *testing.T) {
	ctx := context.Background()
	d, g, s, c := clientSetup(t)
	allow := func(id uuid.UUID, ok bool) {
		g.mu.Lock()
		g.objects[id.String()] = ok
		g.mu.Unlock()
	}
	agent, writer, archived := uuid.New(), uuid.New(), uuid.New()
	for a, status := range map[uuid.UUID]string{agent: "active", writer: "active", archived: "active"} {
		clientExec(t, d, c.Workspace, `INSERT INTO agents (id, name, status, workspace_id, created_by, slug) VALUES ($1, 'A', $2, $3, 'u', $4)`,
			a, status, c.Workspace.ID(), a.String())
	}
	allow(agent, true)
	allow(writer, true)
	runner := &acceptanceRunner{}
	x := NewTaskDefs(s, TaskDefPorts{Triggers: taskDefFakeTriggers{}, Runner: runner})
	save := func(name string, by uuid.UUID, steps ...api.TaskStep) (string, error) {
		row, err := x.Create(ctx, c, TaskDefCreate{Name: name, Description: "Do " + name, AgentID: by, Parameters: []byte(`{"n":1}`), Steps: steps})
		return row.ID.String(), err
	}
	must := func(id string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	research, draft := must(save("research", writer)), must(save("draft", writer))
	report := must(save("report", agent, api.TaskStep{Key: "facts", TaskDefinitionID: strings.ToUpper(research)},
		api.TaskStep{Key: "text", TaskDefinitionID: draft, After: []string{"facts"}}))

	step := func(id string) api.TaskStep { return api.TaskStep{Key: "a", TaskDefinitionID: id} }
	var invalid *TaskDefInvalidError
	for name, steps := range map[string][]api.TaskStep{
		"gone":           {step(uuid.NewString())},
		"with own steps": {step(report)},
		"cycle":          {{Key: "a", TaskDefinitionID: research, After: []string{"a"}}},
	} {
		if _, err := save(name, agent, steps...); !errors.As(err, &invalid) {
			t.Errorf("%s: %v", name, err)
		}
	}

	allow(writer, false)
	if _, err := save("not mine", agent, step(research)); !errors.Is(err, ErrDenied) {
		t.Fatalf("a step by an agent its author may not run: %v", err)
	}
	if _, err := x.Run(ctx, c, uuid.MustParse(report), wirejson.Object{}, "api"); !errors.Is(err, ErrDenied) || runner.got != nil {
		t.Fatalf("a start by someone who may not run a step's agent: %v", err)
	}
	allow(writer, true)

	if _, err := x.Run(ctx, c, uuid.MustParse(report), wirejson.Object{}, "api"); err != nil {
		t.Fatal(err)
	}
	got := runner.got.Steps
	if len(got) != 2 || got[0].Key != "facts" || got[0].TaskDefinitionID != research || got[0].Description != "Do research" || got[0].AgentID != writer.String() ||
		got[0].AgentName != "A" || string(got[0].Parameters) != `{"n":1}` || got[1].Key != "text" || len(got[1].After) != 1 || got[1].After[0] != "facts" {
		t.Fatalf("run = %+v", got)
	}
	def, ok, err := (&Lookup{DB: d}).TaskDefinition(ctx, c.Workspace, report)
	if err != nil || !ok || len(def.Resolved) != 2 || len(def.Steps) != 2 || def.Resolved[1].Name != "draft" {
		t.Fatalf("what a trigger starts = %+v %v %v", def, ok, err)
	}

	var stepOf *TaskDefStepOfError
	if _, err := x.Delete(ctx, c, uuid.MustParse(research)); !errors.As(err, &stepOf) || !strings.Contains(err.Error(), "report") {
		t.Fatalf("deleting a step: %v", err)
	}
	if _, err := x.Update(ctx, c, uuid.MustParse(research), TaskDefPatch{SetSteps: true, Steps: []api.TaskStep{step(draft)}}); !errors.As(err, &stepOf) {
		t.Fatalf("steps for a step: %v", err)
	}
	id := uuid.MustParse(report)
	if _, err := x.Update(ctx, c, id, TaskDefPatch{SetSteps: true, Steps: []api.TaskStep{step(report)}}); !errors.As(err, &invalid) {
		t.Fatalf("a task as its own step: %v", err)
	}
	if row, err := x.Update(ctx, c, id, TaskDefPatch{Name: ptr("Report 2")}); err != nil || row.Steps == nil {
		t.Fatalf("an update that leaves the steps alone: %s %v", row.Steps, err)
	}
	if row, err := x.Update(ctx, c, id, TaskDefPatch{SetSteps: true}); err != nil || row.Steps != nil {
		t.Fatalf("cleared steps = %s %v", row.Steps, err)
	}
	if ok, err := x.Delete(ctx, c, uuid.MustParse(research)); err != nil || !ok {
		t.Fatalf("deleting a task no longer a step: %v %v", ok, err)
	}
	old := must(save("old", archived))
	clientExec(t, d, c.Workspace, `UPDATE agents SET status = 'archived' WHERE id = $1`, archived)
	if _, err := save("archived", agent, step(old)); !errors.As(err, &invalid) || !strings.Contains(err.Error(), "archived") {
		t.Fatalf("a step by an archived agent: %v", err)
	}
}

// A step can be an agent and what it is asked, in a saved task and in one that starts without being saved.
func TestAStepWithItsOwnAgentAndText(t *testing.T) {
	ctx := context.Background()
	d, g, s, c := clientSetup(t)
	agent, checker, archived := uuid.New(), uuid.New(), uuid.New()
	for a, status := range map[uuid.UUID]string{agent: "active", checker: "active", archived: "archived"} {
		clientExec(t, d, c.Workspace, `INSERT INTO agents (id, name, status, workspace_id, created_by, slug) VALUES ($1, 'A', $2, $3, 'u', $4)`,
			a, status, c.Workspace.ID(), a.String())
	}
	allow := func(id uuid.UUID, ok bool) {
		g.mu.Lock()
		g.objects[id.String()] = ok
		g.mu.Unlock()
	}
	allow(agent, true)
	allow(checker, true)
	allow(archived, true)
	runner := &acceptanceRunner{}
	x := NewTaskDefs(s, TaskDefPorts{Triggers: taskDefFakeTriggers{}, Runner: runner})
	own := api.TaskStep{Key: "facts", AgentID: agent.String(), Description: "Find", Parameters: []byte(`{"n":1}`),
		Acceptance: &api.TaskAcceptance{AgentID: checker.String(), Repairs: 1}}
	row, err := x.Create(ctx, c, TaskDefCreate{Name: "T", Description: "Join", AgentID: agent, Parameters: []byte(`{}`), Steps: []api.TaskStep{own}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.Run(ctx, c, row.ID, wirejson.Object{}, "api"); err != nil {
		t.Fatal(err)
	}
	unsaved, err := x.ResolveSteps(ctx, c, []api.TaskStep{own, {Key: "text", AgentID: agent.String(), Description: "Write", After: []string{"facts"}}})
	if err != nil || len(unsaved) != 2 || len(unsaved[1].After) != 1 {
		t.Fatalf("unsaved = %+v, %v", unsaved, err)
	}
	for _, got := range []api.ResolvedTaskStep{runner.got.Steps[0], unsaved[0]} {
		if got.Name != "facts" || got.TaskDefinitionID != "" || got.AgentID != agent.String() || got.AgentName != "A" || got.Description != "Find" ||
			strings.ReplaceAll(string(got.Parameters), " ", "") != `{"n":1}` || got.Acceptance == nil || *got.Acceptance != *own.Acceptance {
			t.Errorf("step = %+v", got)
		}
	}

	with := func(change func(*api.TaskStep)) []api.TaskStep {
		s := own
		change(&s)
		return []api.TaskStep{s}
	}
	var invalid *TaskDefInvalidError
	for want, steps := range map[string][]api.TaskStep{
		"needs agent_id and description": with(func(s *api.TaskStep) { s.Description = " " }),
		"which has its own agent":        with(func(s *api.TaskStep) { s.TaskDefinitionID = row.ID.String() }),
		"does not exist":                 with(func(s *api.TaskStep) { s.AgentID = uuid.NewString() }),
		"is archived":                    with(func(s *api.TaskStep) { s.AgentID = archived.String() }),
		"step 'facts': Agent":            with(func(s *api.TaskStep) { s.Acceptance = &api.TaskAcceptance{AgentID: archived.String()} }),
		"session is set by":              with(func(s *api.TaskStep) { s.Parameters = []byte(`{"session":{}}`) }),
		"more than 20000":                with(func(s *api.TaskStep) { s.Description = strings.Repeat("a", 20001) }),
		"'ghost'":                        with(func(s *api.TaskStep) { s.After = []string{"ghost"} }),
	} {
		if _, err := x.ResolveSteps(ctx, c, steps); !errors.As(err, &invalid) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	checked, err := x.Create(ctx, c, TaskDefCreate{Name: "Checked", Description: "d", AgentID: agent, Parameters: []byte(`{}`), Acceptance: own.Acceptance})
	if err != nil {
		t.Fatal(err)
	}
	allow(checker, false)
	if _, err := x.ResolveSteps(ctx, c, []api.TaskStep{{Key: "a", TaskDefinitionID: checked.ID.String()}}); !errors.Is(err, ErrDenied) {
		t.Fatalf("a saved task whose check the caller may not run: %v", err)
	}
	for name, id := range map[string]uuid.UUID{"its own": checked.ID, "a step's": row.ID} {
		if _, err := x.Run(ctx, c, id, wirejson.Object{}, "api"); !errors.Is(err, ErrDenied) {
			t.Fatalf("starting a task whose check, %s, the caller may not run: %v", name, err)
		}
	}
	if _, err := x.ResolveSteps(ctx, c, []api.TaskStep{own}); !errors.Is(err, ErrDenied) {
		t.Fatalf("a check by an agent the caller may not run: %v", err)
	}
	allow(agent, false)
	if _, err := x.ResolveSteps(ctx, c, with(func(s *api.TaskStep) { s.Acceptance = nil })); !errors.Is(err, ErrDenied) {
		t.Fatalf("a step by an agent the caller may not run: %v", err)
	}
}

// Whichever of the two comes first, a task is never saved with a step that is gone.
func TestSavingATaskAndDeletingItsStepCannotBothHappen(t *testing.T) {
	ctx := context.Background()
	d, g, s, c := clientSetup(t)
	agent := uuid.New()
	clientExec(t, d, c.Workspace, `INSERT INTO agents (id, name, status, workspace_id, created_by, slug) VALUES ($1, 'A', 'active', $2, 'u', 'a')`, agent, c.Workspace.ID())
	g.mu.Lock()
	g.objects[agent.String()] = true
	g.mu.Unlock()
	x := NewTaskDefs(s, TaskDefPorts{Triggers: taskDefFakeTriggers{}})
	in := TaskDefCreate{Name: "T", Description: "d", AgentID: agent, Parameters: []byte(`{}`)}
	whole, err := x.Create(ctx, c, in)
	if err != nil {
		t.Fatal(err)
	}
	for range 20 {
		part, err := x.Create(ctx, c, in)
		if err != nil {
			t.Fatal(err)
		}
		saved := make(chan error)
		go func() {
			_, err := x.Update(ctx, c, whole.ID, TaskDefPatch{SetSteps: true, Steps: []api.TaskStep{{Key: "a", TaskDefinitionID: part.ID.String()}}})
			saved <- err
		}()
		deleted, derr := x.Delete(ctx, c, part.ID)
		serr := <-saved
		if (serr == nil) == (derr == nil && deleted) {
			t.Fatalf("saved with the step: %v; step deleted: %v %v", serr, deleted, derr)
		}
		if _, err := x.Update(ctx, c, whole.ID, TaskDefPatch{SetSteps: true}); err != nil {
			t.Fatal(err)
		}
	}
}
