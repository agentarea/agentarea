package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

type agentFound struct{ agentsapi.Lookup }

func (agentFound) AgentExists(context.Context, scope.Workspace, string) (bool, error) {
	return true, nil
}

// asksOnce is a running workflow whose CLI waits for one approval.
type asksOnce struct{ fakeExecutor }

func (*asksOnce) Query(_ context.Context, _, _ string, out any, _ ...any) error {
	raw, err := json.Marshal([]api.PendingEscalationView{{EscalationID: "e1", ToolName: "shell"}})
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// What a CLI asks for on a machine goes past its sandbox with the machine user's rights: whoever
// started the task may refuse it, and only who manages the machine may approve it.
func TestOnlyWhoManagesTheMachineApprovesWhatItsCLIAsks(t *testing.T) {
	d := openDB(t)
	p, _ := seed(t, d)
	ws, err := scope.NewWorkspace(p.WorkspaceID, "")
	if err != nil {
		t.Fatal(err)
	}
	client, onMachine, plain := uuid.NewString(), uuid.NewString(), uuid.NewString()
	ctx := context.Background()
	if err := d.Write(ctx, ws, func(ctx context.Context, s db.Session) error {
		return errors.Join(
			store.Runs{}.CreateTask(ctx, s, store.NewTask{ID: onMachine, AgentID: p.AgentID, Description: "d", Status: "running",
				CreatedBy: p.UserID, Metadata: map[string]any{runnerClientKey: client}}, time.Now()),
			store.Runs{}.CreateTask(ctx, s, store.NewTask{ID: plain, AgentID: p.AgentID, Description: "d", Status: "running",
				CreatedBy: p.UserID}, time.Now()))
	}); err != nil {
		t.Fatal(err)
	}
	starter := callerIn(t, p.WorkspaceID, p.UserID)
	unreachable := errors.New("graph unreachable")
	manages, graphErr := false, error(nil)
	x := &asksOnce{fakeExecutor{status: durable.Result{Status: durable.StatusRunning}}}
	s := NewSurface(SurfaceDeps{DB: d, Executor: x, Agents: agentFound{}, Log: quiet(), Now: fixedNow,
		Admin: func(context.Context) error { return authz.ErrNotWorkspaceAdmin },
		ManagesClientMachine: func(_ context.Context, _ authn.Caller, id string) (bool, error) {
			if id != client {
				t.Errorf("asked about client %s", id)
			}
			return manages, graphErr
		}})
	ctx = authn.WithCaller(ctx, starter)
	routes := map[string]func(task string, approved bool) error{
		"api": func(task string, approved bool) error {
			_, err := s.ResolveEscalation(ctx, p.AgentID, task, Resolution{EscalationID: "e1", Approved: approved})
			return err
		},
		"mcp": func(task string, approved bool) error {
			_, err := s.PlatformRuns().ResolveEscalation(ctx, starter, task, "e1", approved, "")
			return err
		},
	}
	for name, resolve := range routes {
		x.signals, manages, graphErr = nil, false, nil
		err := resolve(onMachine, true)
		var he *httpx.Error
		if err == nil || len(x.signals) != 0 || (errors.As(err, &he) && he.Status != http.StatusForbidden) {
			t.Fatalf("%s: the starter approved a command on another's machine: %v %v", name, err, x.signals)
		}
		graphErr = unreachable
		if err := resolve(onMachine, true); !errors.Is(err, unreachable) || len(x.signals) != 0 {
			t.Fatalf("%s: an unreachable graph: %v %v", name, err, x.signals)
		}
		graphErr = nil
		if err := resolve(onMachine, false); err != nil || len(x.signals) != 1 {
			t.Fatalf("%s: the starter refuses: %v %v", name, err, x.signals)
		}
		if err := resolve(plain, true); err != nil || len(x.signals) != 2 {
			t.Fatalf("%s: a run on no machine: %v %v", name, err, x.signals)
		}
		manages = true
		if err := resolve(onMachine, true); err != nil || len(x.signals) != 3 {
			t.Fatalf("%s: the machine's manager approves: %v %v", name, err, x.signals)
		}
		person := starter
		starter.Credential = &authn.Credential{Kind: authn.KindTurn, KeyID: "turn-1", Surface: authn.SurfaceAPI}
		ctx = authn.WithCaller(context.Background(), starter)
		if err := resolve(onMachine, true); !refusedAsAgent(err) || len(x.signals) != 3 {
			t.Fatalf("%s: the model approved in the manager's own turn: %v %v", name, err, x.signals)
		}
		starter = person
		ctx = authn.WithCaller(context.Background(), starter)
	}
}
