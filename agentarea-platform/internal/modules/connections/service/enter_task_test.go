package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

type taskRuntime struct {
	Runtime
	runs bool
	err  error
}

func (taskRuntime) ReleaseTask(context.Context, string, string) error { return nil }

func (r taskRuntime) TaskRuns(context.Context, string, string) (bool, error) { return r.runs, r.err }

func TestOnlyWhoMayActOnATaskEntersItsRunningServer(t *testing.T) {
	denied, down := errors.New("not theirs"), errors.New("graph unreachable")
	person := authn.Caller{}
	agent := authn.Caller{Principal: authn.Principal{Subject: &authn.Subject{Kind: authn.SubjectAgent, ID: "a-1"}}}
	allow := func(context.Context, string) error { return nil }
	enter := func(c authn.Caller, rt Runtime, access func(context.Context, string) error, start ...bool) error {
		s := &Service{d: Deps{Runtime: rt, TaskAccess: access}}
		return s.EnterTask(context.Background(), c, uuid.New(), "t-1", len(start) > 0)
	}

	if err := enter(person, taskRuntime{runs: true}, allow); err != nil {
		t.Errorf("who may act on the task: %v", err)
	}
	if err := enter(person, taskRuntime{runs: true}, func(context.Context, string) error { return denied }); !errors.Is(err, denied) {
		t.Errorf("who may not: %v", err)
	}
	if err := enter(agent, taskRuntime{runs: true}, allow); !errors.As(err, new(*domain.Forbidden)) {
		t.Errorf("an agent: %v", err)
	}
	var refusal *ProxyRefusal
	if err := enter(person, taskRuntime{}, allow); !errors.As(err, &refusal) || refusal.Status != http.StatusConflict {
		t.Errorf("a server that does not run: %v", err)
	}
	if err := enter(person, taskRuntime{}, allow, true); err != nil {
		t.Errorf("who asks to open something in it: %v", err)
	}
	if err := enter(person, taskRuntime{}, func(context.Context, string) error { return denied }, true); !errors.Is(err, denied) {
		t.Errorf("who may not and asks to start it: %v", err)
	}
	if err := enter(person, taskRuntime{err: down}, allow); !errors.Is(err, down) {
		t.Errorf("an undecided state: %v", err)
	}
	if err := enter(person, taskRuntime{runs: true}, nil); !errors.As(err, new(*domain.Unavailable)) {
		t.Errorf("a deployment that cannot check: %v", err)
	}
}
