package service

import (
	"context"
	"errors"
	"math"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
)

// A key bound to the agent is no grant of its own: its issuer must still be
// allowed to run the agent on every call, so taking invoke away stops the key.
func TestA2AStartAsksExecuteOfEveryKey(t *testing.T) {
	s, p, _, _, _, _ := createSurface(t)
	denied := errors.New("Permission denied")
	allowed := false
	var asked []string
	s.d.Permissions = func(_ context.Context, _ authn.Caller, permission, _, id string) error {
		asked = append(asked, permission+" "+id)
		if allowed {
			return nil
		}
		return denied
	}
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "ws")
	key := func(bound string) context.Context {
		return authn.WithCaller(context.Background(), authn.Caller{Principal: authn.Principal{
			UserID: p.UserID, BoundWorkspaceID: p.WorkspaceID, BoundAgentID: bound,
			Credential: &authn.Credential{Kind: authn.KindAPIKey, KeyID: "k"},
		}, Workspace: ws})
	}
	if _, err := s.A2A().Start(key(""), agentsapi.A2AStart{AgentID: p.AgentID, Description: "go"}); !errors.Is(err, denied) {
		t.Fatalf("a personal key without execute started a run: %v", err)
	}
	if _, err := s.A2A().Start(key(p.AgentID), agentsapi.A2AStart{AgentID: p.AgentID, Description: "go"}); !errors.Is(err, denied) {
		t.Fatalf("the agent's own key started a run its issuer may not: %v", err)
	}
	allowed = true
	if _, err := s.A2A().Start(key(p.AgentID), agentsapi.A2AStart{AgentID: p.AgentID, Description: "go"}); err != nil {
		t.Fatalf("the agent's own key, issuer allowed: %v", err)
	}
	want := "execute " + p.AgentID
	if len(asked) != 3 || asked[0] != want || asked[1] != want || asked[2] != want {
		t.Fatalf("asked %v", asked)
	}
}

func TestAnA2AClientCannotSteerTheRunWithItsMetadata(t *testing.T) {
	s, p, _, _, _, ctx := createSurface(t)
	c, _ := authn.CallerFrom(ctx)
	steers := map[string]any{"steps": []any{map[string]any{"key": "a", "agent_id": uuid.NewString(), "ask": "x"}}, "steps_state": map[string]any{"complete": true},
		"acceptance": map[string]any{"agent_id": uuid.NewString()}, "runner_client_id": "x", "runner_session_id": "x", "runner_lost_outputs": true, "workspace_task_id": uuid.NewString(),
		"end_user_id": "victim", "app_metadata": map[string]any{"plan": "pro"}, "task_webhook": map[string]any{"url": "https://evil.example"},
		"connection_accounts": []any{"a"}, "project_id": uuid.NewString(), "parent_task_id": uuid.NewString(), "some_future_key": true}
	sent := map[string]any{"chat": "c1"}
	for k, v := range steers {
		sent[k] = v
	}
	id, err := s.A2A().Start(ctx, agentsapi.A2AStart{AgentID: p.AgentID, Description: "go", Metadata: map[string]any{"source": "a2a"}, ClientMetadata: sent})
	if err != nil {
		t.Fatal(err)
	}
	tk, ok, err := s.loadTask(ctx, c.Workspace, id)
	if err != nil || !ok {
		t.Fatalf("load %v %v", ok, err)
	}
	for k := range steers {
		if v, kept := tk.Metadata.Get(k); kept {
			t.Errorf("the client set %s = %v", k, v)
		}
	}
	own, _ := tk.Metadata.Get("a2a_client_metadata")
	kept, _ := own.(wirejson.Object)
	if v, _ := kept.Get("chat"); v != "c1" || len(kept) != len(sent) {
		t.Fatalf("the client's own metadata = %v", own)
	}
	if v, _ := tk.Metadata.Get("source"); v != "a2a" {
		t.Fatalf("the platform's metadata lost: source = %v", v)
	}
}

func TestA2AAgentTasksRefusesAnOffsetPastInt32(t *testing.T) {
	s, p, _, _, _, ctx := createSurface(t)
	_, _, err := s.A2A().AgentTasks(ctx, p.AgentID, 10, math.MaxInt32+1)
	if he := (*httpx.Error)(nil); !errors.As(err, &he) || he.Status != http.StatusBadRequest {
		t.Fatalf("an offset past int32: %v", err)
	}
	if _, _, err := s.A2A().AgentTasks(ctx, p.AgentID, 10, math.MaxInt32); err != nil {
		t.Fatal(err)
	}
}

// An agent's A2A endpoint acts on that agent's tasks only: another agent's
// task, even in the same workspace, is not found there.
func TestA2ATaskMethodsActOnTheAgentsOwnTasks(t *testing.T) {
	s, p, _, _, _, ctx := createSurface(t)
	got, err := s.Create(ctx, CreateRequest{AgentID: p.AgentID, Description: "go"})
	if err != nil {
		t.Fatal(err)
	}
	task, other := got.Task.ID, uuid.NewString()
	if _, ok, err := s.A2A().Task(ctx, other, task, false); err != nil || ok {
		t.Fatalf("another agent's task was read: %v %v", ok, err)
	}
	if ok, err := s.A2A().Cancel(ctx, other, task); err != nil || ok {
		t.Fatalf("another agent's task was cancelled: %v %v", ok, err)
	}
	if err := s.A2A().SetParameters(ctx, other, task, wirejson.Object{{Key: "k", Value: "v"}}); !errors.Is(err, agentsapi.ErrA2ATaskNotFound) {
		t.Fatalf("another agent's task took parameters: %v", err)
	}
	own, ok, err := s.A2A().Task(ctx, p.AgentID, task, false)
	if err != nil || !ok || own.Status != "running" || len(own.Parameters) != 0 {
		t.Fatalf("the agent's own task: %+v %v %v", own, ok, err)
	}
	if err := s.A2A().SetParameters(ctx, p.AgentID, task, wirejson.Object{{Key: "k", Value: "v"}}); err != nil {
		t.Fatal(err)
	}
}
