package service

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
)

// A v2 bundle: one connections list, an MCP server and an API connection,
// which an agent and a project name by key alone.
const connectionsBundle = `
schema_version: "2"
name: both
connections:
  - kind: openapi
    key: crm
    name: CRM
    base_url: https://crm.example.com
    spec_url: https://crm.example.com/openapi.json
  - kind: mcp
    key: search
    name: Search
    json_spec: {type: url, url: "https://search.example/mcp"}
agents:
  - {key: a, name: A, model: us-model, connections: [crm, search]}
policies:
  - {key: approve-crm, subject: a, target: "tool:conn:crm:*", effect: approval}
projects:
  - {key: p, name: P, agents: [a], connections: [search, crm]}
`

func TestAV2BundleRoundTrips(t *testing.T) {
	b := mustParse(t, connectionsBundle)
	if len(b.MCPs) != 1 || b.MCPs[0].Key != "search" || len(b.OpenAPI) != 1 || b.OpenAPI[0].Key != "crm" {
		t.Fatalf("connections = %+v %+v", b.MCPs, b.OpenAPI)
	}
	if !reflect.DeepEqual(b.Agents[0].Connections, []string{"crm", "search"}) || !reflect.DeepEqual(b.Projects[0].Connections, []string{"search", "crm"}) {
		t.Fatalf("agent %v, project %v", b.Agents[0].Connections, b.Projects[0].Connections)
	}
	dump := b.Dump()
	if v, _ := dump.Get("schema_version"); v != "2" {
		t.Errorf("schema_version = %v", v)
	}
	for _, gone := range []string{"mcps", "openapi"} {
		if _, ok := dump.Get(gone); ok {
			t.Errorf("dump carries v1 %s", gone)
		}
	}
	conns, _ := dump.Get("connections")
	var kinds []string
	for _, c := range conns.([]any) {
		o := c.(wirejson.Object)
		if o[0].Key != "kind" {
			t.Errorf("kind is not first: %v", o)
		}
		k, _ := o.Get("key")
		kinds = append(kinds, pyStr(o[0].Value)+":"+pyStr(k))
	}
	if !reflect.DeepEqual(kinds, []string{"mcp:search", "openapi:crm"}) {
		t.Errorf("connections = %v", kinds)
	}
	round := mustParse(t, mustJSON(t, dump))
	if !reflect.DeepEqual(round.Dump(), dump) {
		t.Errorf("dump does not round-trip:\n%v\n%v", round.Dump(), dump)
	}
}

// A v1 bundle is refused with what to do: the server reads only v2.
func TestAV1BundleIsRefusedWithTheConversion(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"schema version", "schema_version: \"0.1.0\"\nname: x\n", "schema_version '0.1.0' is not supported; this platform reads only bundle v2"},
		{"mcps", "name: x\nmcps: [{key: s, name: S, catalog: c}]\n", "the bundle: 'mcps' is bundle v1"},
		{"openapi", "name: x\nopenapi: []\n", "the bundle: 'openapi' is bundle v1"},
		{"agent mcps", "name: x\nagents: [{key: a, name: A, mcps: [s]}]\n", "agent 'a': 'mcps' is bundle v1"},
		{"agent openapi", "name: x\nagents: [{key: a, name: A, openapi: [s]}]\n", "agent 'a': 'openapi' is bundle v1"},
		{"project mcp", "name: x\nprojects: [{key: p, name: P, mcp: [s]}]\n", "project 'p': 'mcp' is bundle v1"},
		{"policy target", "name: x\nagents: [{key: a, name: A}]\npolicies: [{key: p, subject: a, target: 'tool:openapi:crm:list', effect: deny}]\n",
			"target 'tool:openapi:crm:list' is the v1 name of a connection's tool; write tool:conn:crm:list"},
		{"no kind", "name: x\nconnections: [{key: s, name: S, catalog: c}]\n", "connections.0.kind\n  Field required"},
		{"unknown kind", "name: x\nconnections: [{kind: graphql, key: s, name: S}]\n", "connections.0.kind\n  Input should be 'mcp' or 'openapi'"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseBundle(c.src)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v\nwant %q", err, c.want)
			}
			if strings.Contains(c.want, "bundle v1") && !strings.Contains(err.Error(), "agentarea convert") {
				t.Fatalf("err = %v names no conversion", err)
			}
		})
	}
}

// One key space: an MCP server and an API connection may not share a key.
func TestAConnectionKeyIsUniqueAcrossKinds(t *testing.T) {
	f := newDeployFixture(t)
	p := analyzeWith(t, f, `
name: dup
connections:
  - {kind: mcp, key: crm, name: CRM MCP, json_spec: {type: url, url: "https://crm/mcp"}}
  - {kind: openapi, key: crm, name: CRM, base_url: "https://crm", spec_url: "https://crm/spec"}
`, nil)
	if got := blockMessages(p); !reflect.DeepEqual(got, []string{"duplicate connection key 'crm'"}) {
		t.Fatalf("blocks = %q", got)
	}
}

// Both kinds install from one list: the agent's tools follow its connections
// in order, and the project groups both.
func TestBothKindsInstallFromOneConnectionsList(t *testing.T) {
	f := newDeployFixture(t)
	f.w.b.d.MCPs = &recordingMCPs{log: f.log, names: map[string]string{}, updates: map[string]catalogapi.BundleMCPUpdate{},
		stored: map[string]map[string]string{}}
	b := mustParse(t, connectionsBundle)
	in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{}}
	res, err := in.install(context.Background(), &b, wirejson.Object{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var tools []string
	for _, tool := range f.agents.created[0].Tools {
		tools = append(tools, tool.Type+":"+tool.Name)
	}
	mcpID, apiID := "", ""
	for _, e := range res.Entities {
		if e.Kind == KindMCP {
			mcpID = *e.ID
		}
		if e.Kind == KindOpenAPI {
			apiID = *e.ID
		}
	}
	if mcpID == "" || apiID == "" {
		t.Fatalf("entities = %+v", res.Entities)
	}
	if !reflect.DeepEqual(tools, []string{"connection:" + apiID, "connection:" + mcpID}) {
		t.Fatalf("agent tools = %v", tools)
	}
	var project string
	for _, c := range f.log.calls {
		if strings.HasPrefix(c, "create project") {
			project = c
		}
	}
	if !strings.Contains(project, "conn["+strings.Join(sortedPair(mcpID, apiID), ",")+"]") {
		t.Fatalf("project = %q", project)
	}
	var rules []string
	for _, c := range f.log.calls {
		if strings.HasPrefix(c, "create rule") {
			rules = append(rules, c)
		}
	}
	if len(rules) != 1 || !strings.Contains(rules[0], "approval tool:conn:crm:*") {
		t.Fatalf("rules = %q", rules)
	}
}

func sortedPair(a, b string) []string {
	if a > b {
		return []string{b, a}
	}
	return []string{a, b}
}

func TestASchemaVersionWrittenAsTheNumberTwoParses(t *testing.T) {
	for _, src := range []string{"schema_version: 2\nname: n\n", `{"schema_version": 2, "name": "n"}`} {
		b, err := ParseBundle(src)
		if err != nil || b.SchemaVersion != BundleSchemaVersion {
			t.Fatalf("%s: %+v %v", src, b.SchemaVersion, err)
		}
	}
	if _, err := ParseBundle("schema_version: 1\nname: n\n"); err == nil {
		t.Fatal("schema_version 1 parsed")
	}
}
