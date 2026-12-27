package runner

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/workflows"
)

// The machine is a colleague's laptop: whatever they may do to the task, nobody but its owner
// has a CLI there do what they say, not even as one of several who wrote to the turn.
func TestAPersonalMachineTakesTurnsOnlyFromItsOwner(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c, turns := helloed(t, ctx, r)
	const owner = "owner-1"
	r.graph.mu.Lock()
	r.graph.manage[authz.UserSubject(owner)] = map[string]bool{machineID: true}
	r.graph.mu.Unlock()
	r.machines.own(owner)
	r.tasks.writtenBy(owner)
	mine, admin, agent := workflows.RunnerActor{Type: "user", ID: owner}, workflows.RunnerActor{Type: "user", ID: "admin-1"}, workflows.RunnerActor{Type: "agent", ID: agentID}
	for name, req := range map[string]workflows.RunnerTurnRequest{
		"an admin":                   {Actor: &admin},
		"an agent":                   {Actor: &agent},
		"an admin, then its owner":   {Actor: &mine, Senders: []workflows.RunnerActor{admin, mine}},
		"someone of an unknown kind": {Actor: &workflows.RunnerActor{Type: "robot", ID: owner}},
		"nobody who signed it":       {Actor: &mine, Senders: []workflows.RunnerActor{mine, {}}},
		"a monitored stream":         {Actor: &mine, Senders: []workflows.RunnerActor{{Type: "stream", ID: "m1"}}},
	} {
		req.TaskID, req.TurnKey, req.SendersKnown = turnTaskID, "1.1", true
		if _, err := turns.RunTurn(ctx, workflows.RunnerTurnCall{Request: req}); err == nil {
			t.Errorf("%s had a turn run", name)
		} else if a := new(durable.ApplicationError); !errors.As(err, &a) || a.Type != "MachineNotAllowed" || !a.NonRetryable {
			t.Errorf("%s: %v", name, err)
		}
	}

	updates := make(chan workflows.RunnerTurnUpdate, 8)
	go func() {
		_, _ = turns.RunTurn(ctx, workflows.RunnerTurnCall{
			Request:    workflows.RunnerTurnRequest{TaskID: turnTaskID, AgentID: agentID, WorkspaceID: wsID, Iteration: 1, TurnKey: "1.1", Message: "do it", Actor: &mine, SendersKnown: true},
			WorkflowID: "task-" + turnTaskID, Heartbeat: func() {},
			Signal: func(_ context.Context, u workflows.RunnerTurnUpdate) error { updates <- u; return nil },
		})
	}()
	// The agent's instructions are others' to edit.
	if f := readFrame(t, ctx, c); f["type"] != "turn.assign" || f["instructions"] != "" {
		t.Fatalf("the owner's turn: %v", f)
	}
	steer := func(id, sender string) {
		r.broker.deliveries <- map[string]string{"task_id": turnTaskID, "turn_key": "1.1", "kind": "steer", "message_id": id,
			"text": "also this", "sender_type": "user", "sender_id": sender}
	}
	steer("theirs", "admin-1")
	r.broker.deliveries <- map[string]string{"task_id": turnTaskID, "turn_key": "1.1", "kind": "steer", "message_id": "unsigned", "text": "x"}
	steer("mine", owner)
	if f := readFrame(t, ctx, c); f["type"] != "turn.steer" || f["message_id"] != "mine" {
		t.Fatalf("reached the machine: %v", f)
	}
	decide := func(by string) map[string]any {
		r.broker.deliveries <- map[string]string{"task_id": turnTaskID, "turn_key": "1.1", "kind": "decision", "request_id": "r1", "approved": "true", "resolved_by": by}
		return readFrame(t, ctx, c)
	}
	for by, want := range map[string]bool{"admin-1": false, "": false, owner: true} {
		if f := decide(by); f["type"] != "approval.decision" || f["approved"] != want {
			t.Errorf("approved by %q: %v", by, f)
		}
	}
	for {
		select {
		case u := <-updates:
			for _, s := range u.Steers {
				if s.MessageID == "theirs" && s.Refused && !s.Accepted {
					return
				}
			}
		case <-ctx.Done():
			t.Fatal("the run never heard that the message was refused")
		}
	}
}

// The task carries the owner's name but not their words: a trigger, a colleague's agent or the
// model in one of their own turns made it.
func TestAPersonalMachineRefusesATaskItsOwnerDidNotWrite(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, turns := helloed(t, ctx, r)
	r.graph.mu.Lock()
	r.graph.manage[authz.UserSubject("owner-1")] = map[string]bool{machineID: true}
	r.graph.mu.Unlock()
	r.machines.own("owner-1")
	mine := workflows.RunnerActor{Type: "user", ID: "owner-1"}
	refused := func(name string, sendersKnown bool) {
		t.Helper()
		_, err := turns.RunTurn(ctx, workflows.RunnerTurnCall{Request: workflows.RunnerTurnRequest{TaskID: turnTaskID, TurnKey: "1.1", Actor: &mine, SendersKnown: sendersKnown}})
		if a := new(durable.ApplicationError); !errors.As(err, &a) || a.Type != "MachineNotAllowed" {
			t.Errorf("%s ran: %v", name, err)
		}
	}
	refused("a task nobody signed", true)
	r.tasks.writtenBy("owner-1")
	refused("a turn from a worker that cannot tell who wrote it", false)
	r.tasks.mu.Lock()
	r.tasks.tasks[turnTaskID].Metadata[api.StepsMetadataKey] = []any{}
	r.tasks.mu.Unlock()
	refused("a task other agents have steps in", true)
}

func TestAFolderIsNamedByKeyNeverByPath(t *testing.T) {
	for _, bad := range []any{"/etc", "../x", "a b", 7, strings.Repeat("a", 65)} {
		if _, err := machineFolder(bad); err == nil {
			t.Errorf("%v was taken for a key", bad)
		}
	}
	if k, err := machineFolder("k-1"); err != nil || k != "k-1" {
		t.Fatal(k, err)
	}
}
