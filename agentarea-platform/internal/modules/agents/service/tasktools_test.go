package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
)

func runsTask(name, id string) domain.Tool {
	return domain.Tool{Type: domain.ToolTask, Name: name, Settings: &domain.Settings{TaskDefinitionID: &id}}
}

func TestATaskToolIsStoredReadAndHeldByItsTask(t *testing.T) {
	const id = "5f0e3c52-1f7c-4d55-9c39-0d6d1c0c7a11"
	raw := wirejson.Object{{Key: "type", Value: "task"}, {Key: "name", Value: "Draft"}, {Key: "settings", Value: wirejson.Object{
		{Key: "task_definition_id", Value: strings.ToUpper(id)}, {Key: "requires_user_confirmation", Value: true}}}}
	var errs fieldErrs
	tool, ok := ParseTool(raw, []any{"tools", 0}, &errs)
	if !ok || taskToolID(tool) != id {
		t.Fatalf("tool = %+v %v", tool, errs)
	}
	targets, tools := liftApprovals([]domain.Tool{tool})
	if !reflect.DeepEqual(targets, []string{"tool:task:" + id}) {
		t.Fatalf("targets = %v", targets)
	}
	if back := applyTargets(tools, targets); back[0].Settings.RequiresUserConfirmation == nil || !*back[0].Settings.RequiresUserConfirmation {
		t.Fatalf("the tick is lost: %+v", back[0].Settings)
	}
	if stored := ToolStored(tools[0]); len(stored) != 3 {
		t.Fatalf("stored = %+v", stored)
	}
}

func TestADeployReplacesOnlyTheTasksItGave(t *testing.T) {
	mine, old, kept, fresh := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	when := "for drafts"
	shell := domain.Tool{Type: domain.ToolCode, Name: "agentarea/shell"}
	held := runsTask("Draft", kept)
	held.Settings.DescriptionOverride = &when
	got := agentToolsWithTasks([]domain.Tool{shell, runsTask("Mine", mine), runsTask("Old", old), held}, catalogapi.BundleAgentTasks{
		Tasks: []catalogapi.BundleAgentTask{{ID: kept, Name: "Draft 2"}, {ID: fresh, Name: "New"}}, ManagedIDs: []string{old, kept}})
	held.Name = "Draft 2"
	if want := []domain.Tool{shell, runsTask("Mine", mine), held, runsTask("New", fresh)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("tools = %+v", got)
	}
}

func TestASavedTaskThatIsAToolKeepsItsAgent(t *testing.T) {
	ctx := context.Background()
	d, g, s, c := clientSetup(t)
	lead, writer, other, archived := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for a, status := range map[uuid.UUID]string{lead: "active", writer: "active", other: "active", archived: "active"} {
		clientExec(t, d, c.Workspace, `INSERT INTO agents (id, name, status, workspace_id, created_by, slug) VALUES ($1, $2, $3, $4, 'u', $5)`,
			a, "Agent "+a.String()[:4], status, c.Workspace.ID(), a.String())
		g.objects[a.String()] = true
	}
	x := NewTaskDefs(s, TaskDefPorts{Triggers: taskDefFakeTriggers{}})
	save := func(by uuid.UUID) string {
		row, err := x.Create(ctx, c, TaskDefCreate{Name: "draft", Description: "Write", AgentID: by, Parameters: []byte(`{}`)})
		if err != nil {
			t.Fatal(err)
		}
		return row.ID.String()
	}
	draft, orphan := save(writer), save(archived)
	clientExec(t, d, c.Workspace, `UPDATE agents SET status = 'archived' WHERE id = $1`, archived)

	tools := []domain.Tool{runsTask("Draft", strings.ToUpper(draft))}
	if err := s.validateTaskTools(ctx, c.Workspace, tools); err != nil {
		t.Fatal(err)
	}
	if st := tools[0].Settings; *st.TaskDefinitionID != draft || *st.AgentID != writer.String() || !localDelegates(lead.String(), tools)[writer.String()] {
		t.Fatalf("settings = %+v", st)
	}
	for name, bad := range map[string][]domain.Tool{
		"no id": {{Type: domain.ToolTask, Name: "t"}}, "gone": {runsTask("t", uuid.NewString())}, "archived agent": {runsTask("t", orphan)},
		"twice": {runsTask("a", draft), runsTask("b", draft)},
	} {
		var invalid *domain.InvalidError
		if err := s.validateTaskTools(ctx, c.Workspace, bad); !errors.As(err, &invalid) || invalid.Code != domain.CodeInvalidTaskTool {
			t.Errorf("%s: %v", name, err)
		}
	}

	column, err := StoredJSON(tools)
	if err != nil {
		t.Fatal(err)
	}
	clientExec(t, d, c.Workspace, `UPDATE agents SET tools = $2::text::json WHERE id = $1`, lead, string(column))
	id := uuid.MustParse(draft)
	var toolOf *TaskDefToolOfError
	if _, err := x.Delete(ctx, c, id); !errors.As(err, &toolOf) || !strings.Contains(err.Error(), "Agent "+lead.String()[:4]) {
		t.Fatalf("deleting it: %v", err)
	}
	if _, err := x.Update(ctx, c, id, TaskDefPatch{AgentID: &other}); !errors.As(err, &toolOf) {
		t.Fatalf("giving it to another agent: %v", err)
	}
	if _, err := x.Update(ctx, c, id, TaskDefPatch{Description: ptr("Write well")}); err != nil {
		t.Fatalf("changing its text: %v", err)
	}
	clientExec(t, d, c.Workspace, `UPDATE agents SET status = 'archived' WHERE id = $1`, lead)
	if _, err := x.Update(ctx, c, id, TaskDefPatch{AgentID: &other}); !errors.As(err, &toolOf) {
		t.Fatalf("giving it to another agent while an archived one has it: %v", err)
	}
	clientExec(t, d, c.Workspace, `UPDATE agents SET tools = '[]' WHERE id = $1`, lead)
	if _, err := x.Update(ctx, c, id, TaskDefPatch{AgentID: &other}); err != nil {
		t.Fatalf("giving it to another agent once no agent has it: %v", err)
	}
	if err := d.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error { return s.keepTaskTools(ctx, sess, tools) }); err == nil {
		t.Fatal("a tool checked against the task's old agent was saved")
	}
	if ok, err := x.Delete(ctx, c, id); err != nil || !ok {
		t.Fatalf("deleting it once no agent has it: %v %v", ok, err)
	}
}
