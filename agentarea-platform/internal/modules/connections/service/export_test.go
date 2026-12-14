package service

import (
	"context"
	"testing"

	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
)

// The export reads an API connection without its secret values: it says which
// headers, query parameters and URL variables are secret, and carries the
// inline spec of a connection with no spec URL.
func TestExportOpenAPIsLeavesSecretsOut(t *testing.T) {
	f := newWritesFixture(t, true, governanceapi.Policy{})
	ctx := context.Background()
	v, err := f.svc.CreateConnection(ctx, f.caller, ConnectionCreate{
		Name: "pets", BaseURL: "https://api.example.com/{tenant}", SpecContent: writesSpecOf(t, writesPetSpec),
		Headers:      []HeaderIn{{Name: "Authorization", Value: "Bearer k"}, {Name: "Accept", Value: "application/json"}},
		Query:        []QueryIn{{Name: "key", Secret: true, Value: "q"}, {Name: "fmt", Value: "json"}},
		URLVariables: []VarIn{{Name: "tenant", Value: "acme"}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.ExportOpenAPIs(ctx, f.caller)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != v.Connection.ID || got[0].Spec == nil || got[0].SpecURL != nil {
		t.Fatalf("export = %+v", got)
	}
	e := got[0]
	if len(e.Headers) != 2 || !e.Headers[0].Secret || e.Headers[0].Value != nil || e.Headers[1].Secret || *e.Headers[1].Value != "application/json" {
		t.Fatalf("headers = %+v", e.Headers)
	}
	if len(e.Query) != 2 || !e.Query[0].Secret || e.Query[0].Value != nil || *e.Query[1].Value != "json" {
		t.Fatalf("query = %+v", e.Query)
	}
	if len(e.Variables) != 1 || e.Variables[0] != "tenant" {
		t.Fatalf("variables = %v", e.Variables)
	}
}
