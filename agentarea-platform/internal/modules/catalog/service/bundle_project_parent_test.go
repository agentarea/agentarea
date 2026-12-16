package service

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
)

const nestedProjectsBundle = `
name: acme
agents: [{key: seller, name: Seller, model: us-model}]
projects:
  - {key: sales, name: Sales, parent: company, agents: [seller]}
  - {key: company, name: Acme}
`

func projectCalls(calls []string) []string {
	var out []string
	for _, c := range calls {
		if strings.Contains(c, " project ") {
			out = append(out, c)
		}
	}
	return out
}

// A bundle's projects nest: the parent is written first, whatever the order
// in the bundle, and the child is created inside it.
func TestAProjectIsCreatedInsideItsParent(t *testing.T) {
	f := newDeployFixture(t)
	b := mustParse(t, nestedProjectsBundle)
	if p := analyzeWith(t, f, nestedProjectsBundle, nil); len(blockMessages(p)) != 0 {
		t.Fatalf("blocks = %q", blockMessages(p))
	}
	_, res, err := f.install(t, &b, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"create project project-1 Acme agents[] conn[] skills[]",
		"create project project-2 Sales agents[agent-1] conn[] skills[] in project-1",
	}
	if got := projectCalls(f.log.calls); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q", got)
	}

	moved := mustParse(t, strings.Replace(nestedProjectsBundle, "parent: company, ", "", 1))
	f.log.calls = nil
	in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{{KindProject, "sales"}: true}}
	if _, err := in.install(context.Background(), &moved, wirejson.Object{}, &priorInstall{bundle: b, result: res}, nil); err != nil {
		t.Fatal(err)
	}
	want = []string{"update project project-2 Sales agents[agent-1] conn[] skills[] managed Sales agents[agent-1] conn[] skills[] in project-1"}
	if got := projectCalls(f.log.calls); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls after leaving the parent = %q", got)
	}
}

func TestAProjectParentIsAnotherProjectOfTheBundle(t *testing.T) {
	f := newDeployFixture(t)
	p := analyzeWith(t, f, `
name: acme
projects:
  - {key: a, name: A, parent: ghost}
  - {key: b, name: B, parent: b}
  - {key: c, name: C, parent: d}
  - {key: d, name: D, parent: c}
`, nil)
	want := []string{
		"project 'a' names unknown parent project 'ghost'",
		"project 'b' is its own parent",
		"project 'c' is inside itself: c -> d -> c",
		"project 'd' is inside itself: d -> c -> d",
	}
	if got := blockMessages(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("blocks = %q", got)
	}
}
