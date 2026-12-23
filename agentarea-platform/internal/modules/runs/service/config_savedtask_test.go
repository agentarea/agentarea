package service

import (
	"context"
	"strings"
	"testing"
	"time"

	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

type savedDefinitions struct {
	configDefinitions
	tasks map[string]api.SavedTask
}

func (f savedDefinitions) SavedTask(_ context.Context, _ Principal, id string) (api.SavedTask, error) {
	if t, ok := f.tasks[id]; ok {
		return t, nil
	}
	return api.SavedTask{}, ErrNotFound
}

func TestResolveRunConfigOffersTheModelASavedTask(t *testing.T) {
	p := testPrincipal()
	const draft, orphan, gone = "11111111-aaaa-4aaa-8aaa-111111111111", "22222222-aaaa-4aaa-8aaa-222222222222", "33333333-aaaa-4aaa-8aaa-333333333333"
	task := func(id string) agentsapi.Tool {
		return agentsapi.Tool{Type: "task", Name: "t", Settings: agentsapi.ToolSettings{TaskDefinitionID: id}}
	}
	saved := func(id, agent string) api.SavedTask {
		return api.SavedTask{Work: api.TaskStep{Name: "Draft post", DefinitionID: id, AgentID: agent, Ask: "Write a post"}, Steps: []api.TaskStep{{Key: "a"}}}
	}
	const archived = "archived-agent"
	svc := New(Deps{
		Agents: configAgents{
			p.AgentID:    {ID: p.AgentID, Name: "Lead", ModelID: "model-1", Tools: []agentsapi.Tool{task(draft), task(orphan), task(gone)}},
			researcherID: {ID: researcherID, Name: "Writer"},
			archived:     {ID: archived, Name: "Old", Archived: true},
		},
		Resolver: configModels{strategy: "static"}, Runtime: configRuntime{},
		Definitions: savedDefinitions{tasks: map[string]api.SavedTask{draft: saved(draft, researcherID), orphan: saved(orphan, archived)}},
		Settings:    RunSettings{OutageWait: api.OutageWait{RetryWindow: time.Minute}, SkillsWindowShare: 0.3},
		Log:         quiet(), Now: fixedNow,
	})
	cfg, err := svc.ResolveRunConfig(context.Background(), p, ResolveInput{})
	if err != nil {
		t.Fatal(err)
	}
	const name = "run_task_draft_post_11111111"
	d := cfg.Delegates[name]
	if len(cfg.Delegates) != 1 || d.Saved == nil || d.AgentID != researcherID || d.AgentName != "Writer" || d.Saved.Work.AgentName != "Writer" || len(d.Saved.Steps) != 1 {
		t.Fatalf("delegates = %+v", cfg.Delegates)
	}
	if def, ok := toolNamed(cfg.Tools, name); !ok || !strings.Contains(def.Description, "Draft post") || !strings.Contains(def.Description, "Write a post") {
		t.Fatalf("tool = %+v %v", def, ok)
	}
}
