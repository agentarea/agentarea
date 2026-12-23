package service

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
)

const taskConnectionsBundle = `
name: ops
connections:
  - {key: billing, kind: openapi, name: Billing, base_url: "https://billing.example.com", spec: {openapi: "3.0.0", paths: {}}}
agents:
  - {key: writer, name: Writer, model: us-model}
tasks:
  - {key: report, name: Report, agent: writer, prompt: "Go", parameters: {lang: ru}, connections: [{billing: [list_invoices]}]}
  - {key: chain, name: Chain, agent: writer, prompt: "Go", steps: [{key: a, agent: writer, prompt: "A", connections: [billing]}]}
`

func TestATaskAndAStepOfABundleListConnectionsAlike(t *testing.T) {
	f := newDeployFixture(t)
	b := mustParse(t, taskConnectionsBundle)
	in, res, err := f.install(t, &b, nil)
	if err != nil {
		t.Fatal(err)
	}
	id := in.connectionID("billing")
	want := map[string]any{"lang": "ru", "connections": []any{map[string]any{"id": id, "allowed_tools": []any{"list_invoices"}}}}
	if got := in.taskSpec(b.Tasks[0]).Parameters; id == "" || !reflect.DeepEqual(got, want) {
		t.Fatalf("task parameters = %v", got)
	}
	if got := in.taskSpec(b.Tasks[1]).Steps[0].Parameters; !reflect.DeepEqual(got, map[string]any{"connections": []any{map[string]any{"id": id}}}) {
		t.Fatalf("step parameters = %v", got)
	}

	again, err := (&bundleAnalyzer{existence: f.w, checks: f.w, prior: &priorInstall{bundle: b, result: res}, shapes: fakeShapes{}, supplied: wirejson.Object{}}).
		analyze(context.Background(), &b)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range again.Entities {
		if e.Kind == KindTask && e.Status != StatusUnchanged {
			t.Fatalf("the same bundle again: %+v", e)
		}
	}
	for i := range res.Entities {
		if res.Entities[i].Kind == KindOpenAPI {
			other := "another"
			res.Entities[i].ID = &other
		}
	}
	moved, err := (&bundleAnalyzer{existence: f.w, checks: f.w, prior: &priorInstall{bundle: b, result: res}, shapes: fakeShapes{}, supplied: wirejson.Object{}}).
		analyze(context.Background(), &b)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range moved.Entities {
		if e.Kind == KindTask && e.Status != StatusWillUpdate {
			t.Fatalf("a connection made anew leaves its tasks as they were: %+v", e)
		}
	}
}

func TestATasksConnectionsAreChecked(t *testing.T) {
	f := newDeployFixture(t)
	unknown := strings.Replace(taskConnectionsBundle, "connections: [billing]", "connections: [ghost]", 1)
	if got := strings.Join(blockMessages(analyzeWith(t, f, unknown, nil)), "\n"); !strings.Contains(got, "task 'chain' references unknown connection 'ghost'") {
		t.Fatalf("blocks = %s", got)
	}
	for name, front := range map[string]string{
		"no tools": "connections: [{billing: []}]\n", "two keys": "connections: [{a: [x], b: [y]}]\n", "twice": "connections: [billing, billing]\n",
		"set twice": "connections: [billing]\nparameters: {connections: [x]}\n", "not a list": "connections: billing\n",
	} {
		if _, _, err := LoadBundleFolder(StrPairs{
			{EntryFile, "schema_version: 2\nname: ops\nagents:\n  include: agents/*.md\ntasks:\n  include: tasks/*.md\n"},
			{"agents/writer.md", "---\nname: writer\nmodel: m\n---\nWrite."},
			{"tasks/t.md", "---\nname: t\nagent: writer\n" + front + "---\nGo\n"},
		}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
