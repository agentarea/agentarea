package service

import (
	"context"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
)

// agentBundleItems records the kind BundleOwned was asked about.
type agentBundleItems struct {
	CatalogItems
	owners map[string]string
	kind   string
}

func (f *agentBundleItems) BundleOwned(_ context.Context, _ scope.Workspace, kind string, ids []string) (map[string]string, error) {
	f.kind = kind
	out := map[string]string{}
	for _, id := range ids {
		if name, ok := f.owners[id]; ok {
			out[id] = name
		}
	}
	return out, nil
}

func TestWithBundlesNamesTheBundleThatManagesEachAgent(t *testing.T) {
	ws, err := scope.NewWorkspace("w1", "")
	if err != nil {
		t.Fatal(err)
	}
	items := &agentBundleItems{owners: map[string]string{"a1": "sales-team"}}
	s := &Service{d: Deps{Catalog: items}}
	views := []View{{Agent: domain.Agent{ID: "a1"}}, {Agent: domain.Agent{ID: "a2"}}}

	if err := s.withBundles(context.Background(), ws, views); err != nil {
		t.Fatal(err)
	}

	if items.kind != "agent" {
		t.Fatalf("asked about kind %q, want agent", items.kind)
	}
	if views[0].Bundle == nil || *views[0].Bundle != "sales-team" {
		t.Fatalf("a1 bundle = %v, want sales-team", views[0].Bundle)
	}
	if views[1].Bundle != nil {
		t.Fatalf("a2 bundle = %q, want none", *views[1].Bundle)
	}
}
