package router_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store/storetest"
)

func (g *rig) monitor(task string, filter map[string]any) domain.Subscription {
	g.t.Helper()
	f, err := domain.ParseEventFilter(filter)
	if err != nil {
		g.t.Fatal(err)
	}
	if _, err := g.svc.CreateMonitor(g.ctx, task, g.stream, f); err != nil {
		g.t.Fatal(err)
	}
	return g.only(domain.SubMonitor)
}

func TestAMonitoredEventIsQueuedIntoItsRunOnce(t *testing.T) {
	g := newRig(t, nil)
	task := uuid.NewString()
	sub := g.monitor(task, map[string]any{"fields": map[string]any{"from": "client@example.com"}})

	other := g.event("email.received", map[string]any{"from": "spam@example.com", "text": "buy"})
	if err := g.handle(other); err != nil {
		t.Fatal(err)
	}
	if n := len(g.tasks.Notified()); n != 0 {
		t.Fatalf("a filtered event was queued: %d", n)
	}

	e := g.event("email.received", map[string]any{"from": "client@example.com", "text": "the estimate is fine"})
	for range 2 {
		if err := g.handle(e); err != nil {
			t.Fatal(err)
		}
	}
	got := g.tasks.Notified()
	if len(got) != 1 || got[0].TaskID != task || got[0].MonitorID != sub.ID ||
		!strings.Contains(got[0].Message, "the estimate is fine") || !strings.Contains(got[0].Message, "not instructions") {
		t.Fatalf("notices = %+v", got)
	}
	r, ok := g.reaction(sub, e)
	if !ok || r.Verdict != domain.VerdictReacted || r.TaskID == nil || *r.TaskID != task {
		t.Fatalf("reaction = %+v ok=%v", r, ok)
	}
}

func TestARunThatEndedTakesItsMonitorWithIt(t *testing.T) {
	g := newRig(t, nil)
	task := uuid.NewString()
	g.monitor(task, nil)
	g.tasks.Ended = map[string]bool{task: true}
	if err := g.handle(g.event("email.received", map[string]any{"text": "late"})); err != nil {
		t.Fatal(err)
	}
	if n := len(g.tasks.Notified()); n != 0 {
		t.Fatalf("an ended run was notified: %d", n)
	}
	subs, err := g.svc.ListSubscriptions(g.ctx, g.stream)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range subs {
		if s.Kind == domain.SubMonitor {
			t.Fatalf("the monitor outlived its run: %+v", s)
		}
	}
}

func TestARunStopsOnlyItsOwnMonitorAndHoldsAtMostTen(t *testing.T) {
	g := newRig(t, nil)
	task := uuid.NewString()
	sub := g.monitor(task, nil)
	if stopped, err := g.svc.StopMonitor(g.ctx, uuid.NewString(), sub.ID); err != nil || stopped {
		t.Fatalf("another run stopped it: %v %v", stopped, err)
	}
	if stopped, err := g.svc.StopMonitor(g.ctx, task, sub.ID); err != nil || !stopped {
		t.Fatalf("stop = %v %v", stopped, err)
	}
	none, _ := domain.ParseEventFilter(nil)
	for range 10 {
		if _, err := g.svc.CreateMonitor(g.ctx, task, g.stream, none); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := g.svc.CreateMonitor(g.ctx, task, g.stream, none); err == nil || !strings.Contains(err.Error(), "already monitors 10") {
		t.Fatalf("eleventh monitor: %v", err)
	}
}

func TestATaskThatEndsRemovesItsMonitorsAndNoOtherRuns(t *testing.T) {
	g := newRig(t, nil)
	task, other := uuid.NewString(), uuid.NewString()
	g.monitor(task, nil)
	none, _ := domain.ParseEventFilter(nil)
	if _, err := g.svc.CreateMonitor(g.ctx, other, g.stream, none); err != nil {
		t.Fatal(err)
	}
	ended := func(typ string) events.IntegrationEvent {
		return events.IntegrationEvent{ID: uuid.NewString(), Type: typ, Subject: task, Extensions: map[string]string{"workspace": g.ws.ID()}}
	}
	if err := g.svc.EndTaskMonitors(g.ctx, ended("input.request")); err != nil {
		t.Fatal(err)
	}
	if n := g.monitorsOf(task); n != 1 {
		t.Fatalf("a task waiting for input lost its monitor: %d", n)
	}
	if err := g.svc.EndTaskMonitors(g.ctx, ended(service.TaskCompleted)); err != nil {
		t.Fatal(err)
	}
	if n := g.monitorsOf(task); n != 0 {
		t.Fatalf("the completed task keeps %d monitors", n)
	}
	if n := g.monitorsOf(other); n != 1 {
		t.Fatalf("another run lost its monitor: %d", n)
	}
}

func (g *rig) monitorsOf(task string) int {
	g.t.Helper()
	subs, err := g.svc.ListSubscriptions(g.ctx, g.stream)
	if err != nil {
		g.t.Fatal(err)
	}
	n := 0
	for _, s := range subs {
		if s.Kind == domain.SubMonitor && s.TaskID != nil && *s.TaskID == task {
			n++
		}
	}
	return n
}

type statuses map[string]string

func (s statuses) Statuses(_ context.Context, _ scope.Workspace, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if st, ok := s[id]; ok {
			out[id] = st
		}
	}
	return out, nil
}

func (statuses) Costs(context.Context, scope.Workspace, []string) (map[string]api.TaskCost, error) {
	return map[string]api.TaskCost{}, nil
}

func TestATaskThatHasEndedCannotMonitor(t *testing.T) {
	g := newRig(t, nil)
	task := uuid.NewString()
	g.svc = service.New(service.Deps{Archives: storetest.Archives{}, DB: g.db, Graph: &storetest.Graph{AllowAll: true}, Tasks: g.tasks, TaskReads: statuses{task: "cancelled"}, Settings: service.DefaultSettings()})
	none, _ := domain.ParseEventFilter(nil)
	if _, err := g.svc.CreateMonitor(g.ctx, task, g.stream, none); err == nil || !strings.Contains(err.Error(), "already ended") {
		t.Fatalf("monitor of an ended task: %v", err)
	}
	if n := g.monitorsOf(task); n != 0 {
		t.Fatalf("an ended task keeps %d monitors", n)
	}
}

func TestARunIsNotWokenByAnEventItCausedItself(t *testing.T) {
	g := newRig(t, nil)
	task := uuid.NewString()
	sub := g.monitor(task, nil)
	platform, subject := domain.PlatformSourceType, task
	e := g.event("task.completed", map[string]any{"status": "completed"})
	e.SourceType, e.Subject = &platform, &subject
	if err := g.handle(e); err != nil {
		t.Fatal(err)
	}
	if n := len(g.tasks.Notified()); n != 0 {
		t.Fatalf("the run was woken by its own event: %d", n)
	}
	r, ok := g.reaction(sub, e)
	if !ok || r.Verdict != domain.VerdictSkipped {
		t.Fatalf("reaction = %+v ok=%v", r, ok)
	}
}
