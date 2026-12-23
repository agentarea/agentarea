package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
)

const agentTasksBundle = `
name: ops
agents:
  - {key: lead, name: Lead, model: us-model, tasks: [draft]}
  - {key: writer, name: Writer, model: us-model}
tasks:
  - {key: draft, name: Draft, agent: writer, prompt: "Write"}
policies:
  - {key: ask, subject: lead, target: "tool:task:draft", effect: approval}
`

func callsAbout(f *deployFixture, words ...string) []string {
	var out []string
	for _, c := range f.log.calls {
		for _, w := range words {
			if strings.Contains(c, w) {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

func TestAnAgentGetsTheTasksItListsOnceTheyExist(t *testing.T) {
	f := newDeployFixture(t)
	b := mustParse(t, agentTasksBundle)
	_, res, err := f.install(t, &b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := callsAbout(f, "set tasks"), []string{"set tasks of agent-1 [{task-1 Draft}] managed=[]"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q", f.log.calls)
	}
	if got := f.rules.rules; len(got) != 1 || got["rule-1"].Target != "tool:task:task-1" {
		t.Fatalf("rules = %+v", got)
	}

	prior := &priorInstall{bundle: b, result: res}
	plan := func(b *Bundle) ImportPreview {
		t.Helper()
		p, err := (&bundleAnalyzer{existence: f.w, checks: f.w, prior: prior, shapes: fakeShapes{}, supplied: wirejson.Object{}}).analyze(context.Background(), b)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	statusOf := func(p ImportPreview, kind EntityKind, key string) EntityStatus {
		for _, e := range p.Entities {
			if e.Kind == kind && e.Key == key {
				return e.Status
			}
		}
		return ""
	}
	if p := plan(&b); statusOf(p, KindAgent, "lead") != StatusUnchanged || statusOf(p, KindPolicy, "ask") != StatusUnchanged {
		t.Fatalf("the same bundle again: %+v", p.Entities)
	}
	without := mustParse(t, strings.Replace(agentTasksBundle, ", tasks: [draft]", "", 1))
	if p := plan(&without); statusOf(p, KindAgent, "lead") != StatusWillUpdate {
		t.Fatalf("a task taken away: %+v", p.Entities)
	}
	in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{{KindAgent, "lead"}: true}}
	if _, err := in.install(context.Background(), &without, wirejson.Object{}, prior, nil); err != nil {
		t.Fatal(err)
	}
	if got := callsAbout(f, "set tasks"); len(got) != 2 || got[1] != "set tasks of agent-1 [] managed=[task-1]" {
		t.Fatalf("calls = %q", got)
	}
}

func TestAFailedInstallTakesTheTasksBackBeforeItDeletesThem(t *testing.T) {
	f := newDeployFixture(t)
	b := mustParse(t, agentTasksBundle)
	f.rules.fail = errors.New("no rules today")
	if _, _, err := f.install(t, &b, nil); err == nil {
		t.Fatal("the install did not fail")
	}
	got := callsAbout(f, "set tasks", "delete")
	want := []string{"set tasks of agent-1 [{task-1 Draft}] managed=[]", "set tasks of agent-1 [] managed=[task-1]", "delete task task-1", "delete agent agent-2", "delete agent agent-1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q", got)
	}
}

func TestATaskAnAgentOrAPolicyNamesMustBeInTheBundle(t *testing.T) {
	f := newDeployFixture(t)
	bad := strings.NewReplacer("tasks: [draft]", "tasks: [ghost]", "tool:task:draft", "tool:task:gone").Replace(agentTasksBundle)
	got := strings.Join(blockMessages(analyzeWith(t, f, bad, nil)), "\n")
	for _, want := range []string{"agent 'lead' lists task 'ghost', which is not a task of this bundle", "policy 'ask' is about task 'gone', which is not a task of this bundle"} {
		if !strings.Contains(got, want) {
			t.Errorf("blocks = %s", got)
		}
	}
}
