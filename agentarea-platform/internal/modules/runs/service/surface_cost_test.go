package service

import (
	"encoding/json"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

type costModelJSON struct {
	Name            string  `json:"name"`
	ModelInstanceID string  `json:"model_instance_id"`
	Payer           string  `json:"payer"`
	Calls           int64   `json:"calls"`
	Tokens          int64   `json:"tokens"`
	Amount          float64 `json:"amount"`
}

type costToolJSON struct {
	Name         string  `json:"name"`
	Server       string  `json:"server"`
	ConnectionID string  `json:"connection_id"`
	Calls        int64   `json:"calls"`
	Failed       int64   `json:"failed"`
	Amount       float64 `json:"amount"`
}

type costJSON struct {
	TaskID   string          `json:"task_id"`
	Currency string          `json:"currency"`
	Total    float64         `json:"total"`
	Charged  float64         `json:"charged"`
	OwnKeys  float64         `json:"own_keys"`
	Models   []costModelJSON `json:"models"`
	Tools    []costToolJSON  `json:"tools"`
	Subtasks []struct {
		TaskID    string          `json:"task_id"`
		AgentID   string          `json:"agent_id"`
		AgentName *string         `json:"agent_name"`
		Status    string          `json:"status"`
		Total     float64         `json:"total"`
		Models    []costModelJSON `json:"models"`
		Tools     []costToolJSON  `json:"tools"`
	} `json:"subtasks"`
}

func TestTaskCostSplitsWhoPaidAndRollsUpSubtasks(t *testing.T) {
	lines := []store.CostLine{
		{Branch: "root", Kind: "model", Name: "gpt-x", Payer: "platform", SubjectID: "mi-1", Calls: 2, Tokens: 150, Amount: "2.000000"},
		{Branch: "root", Kind: "tool", Name: "search", Payer: "platform", SubjectID: "conn-1", Calls: 1, Amount: "0.5"},
		{Branch: "root", Kind: "tool", Name: "registry", Payer: "platform", Calls: 1, Amount: "0.1"},
		{Branch: "root", Kind: "model", Name: "gpt-x", Payer: "workspace", SubjectID: "mi-2", Calls: 1, Tokens: 10, Amount: "0.3"},
		{Branch: "child-a", Kind: "model", Name: "m2", Payer: "platform", Calls: 1, Amount: "2"},
		{Branch: "child-a", Kind: "tool", Name: "t2", Payer: "platform", Calls: 1, Amount: "0.25"},
	}
	calls := []store.ToolCalls{
		{Branch: "root", Tool: "shell", Calls: 4, Failed: 1},
		{Branch: "root", Tool: "search", Server: "Search", ConnectionID: "conn-1", Calls: 2},
		{Branch: "child-a", Tool: "t2", Calls: 1},
	}
	children := []store.TaskChild{
		{ID: "child-a", AgentID: "agent-a", Status: "completed"},
		{ID: "child-b", AgentID: "agent-b", Status: "failed"},
	}
	out, err := taskCostJSON("root", "RUB", lines, calls, children, map[string]string{"agent-a": "Producer"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var got costJSON
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.TaskID != "root" || got.Currency != "RUB" || got.Total != 5.15 || got.Charged != 4.85 || got.OwnKeys != 0.3 {
		t.Fatalf("totals %s", raw)
	}
	if len(got.Models) != 2 || got.Models[0] != (costModelJSON{Name: "gpt-x", ModelInstanceID: "mi-1", Payer: "platform", Calls: 2, Tokens: 150, Amount: 2}) {
		t.Fatalf("models %s", raw)
	}
	wantTools := []costToolJSON{
		{Name: "search", Server: "Search", ConnectionID: "conn-1", Calls: 2, Amount: 0.5},
		{Name: "registry", Calls: 1, Amount: 0.1},
		{Name: "shell", Calls: 4, Failed: 1},
	}
	if len(got.Tools) != len(wantTools) {
		t.Fatalf("tools %s", raw)
	}
	for i, w := range wantTools {
		if got.Tools[i] != w {
			t.Fatalf("tool %d: %+v, want %+v (%s)", i, got.Tools[i], w, raw)
		}
	}
	if len(got.Subtasks) != 2 {
		t.Fatalf("subtasks %s", raw)
	}
	a, b := got.Subtasks[0], got.Subtasks[1]
	if a.AgentName == nil || *a.AgentName != "Producer" || b.AgentName != nil {
		t.Fatalf("agent names %s", raw)
	}
	if a.TaskID != "child-a" || a.AgentID != "agent-a" || a.Total != 2.25 || len(a.Models) != 1 || len(a.Tools) != 1 || a.Tools[0].Amount != 0.25 {
		t.Fatalf("subtask a %s", raw)
	}
	if b.TaskID != "child-b" || b.Status != "failed" || b.Total != 0 || len(b.Models) != 0 || len(b.Tools) != 0 {
		t.Fatalf("subtask without spend %s", raw)
	}
}

func TestTaskCostRefusesAnAmountItCannotRead(t *testing.T) {
	if _, err := taskCostJSON("root", "RUB", []store.CostLine{{Branch: "root", Amount: "x"}}, nil, nil, nil); err == nil {
		t.Fatal("a malformed amount was summed")
	}
}
