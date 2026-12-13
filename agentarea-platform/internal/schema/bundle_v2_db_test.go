package schema

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
)

const beforeBundleV2 = 25

const bundleV1 = `{"schema_version": "0.1.0", "name": "team", "description": "", "setup": [],
 "mcps": [{"key": "github", "name": "GitHub", "catalog": "io.github/github", "json_spec": null, "bindings": {}, "context_secret": null}],
 "openapi": [{"key": "pets", "name": "Petstore", "description": "", "base_url": "https://pets.test", "spec_url": "https://pets.test/spec",
   "spec": null, "headers": {}, "query": {}, "variables": {}}],
 "agents": [{"key": "lead", "name": "Lead", "mcps": ["github"], "openapi": ["pets"], "skills": []},
            {"key": "plain", "name": "Plain", "mcps": [], "skills": []}],
 "policies": [{"key": "p1", "subject": "lead", "target": "tool:mcp:github:create_issue", "effect": "approval"},
              {"key": "p2", "subject": "lead", "target": "tool:openapi:pets:list", "effect": "deny"},
              {"key": "p3", "subject": "lead", "target": "spend", "effect": "cap"}],
 "projects": [{"key": "f", "name": "F", "agents": ["lead"], "mcp": ["github"], "skills": []}]}`

const bundleV2 = `{"schema_version": "2", "name": "team", "description": "", "setup": [],
 "connections": [
   {"kind": "mcp", "key": "github", "name": "GitHub", "catalog": "io.github/github", "json_spec": null, "bindings": {}, "context_secret": null},
   {"kind": "openapi", "key": "pets", "name": "Petstore", "description": "", "base_url": "https://pets.test", "spec_url": "https://pets.test/spec",
    "spec": null, "headers": {}, "query": {}, "variables": {}}],
 "agents": [{"key": "lead", "name": "Lead", "connections": ["github", "pets"], "skills": []},
            {"key": "plain", "name": "Plain", "connections": [], "skills": []}],
 "policies": [{"key": "p1", "subject": "lead", "target": "tool:conn:github:create_issue", "effect": "approval"},
              {"key": "p2", "subject": "lead", "target": "tool:conn:pets:list", "effect": "deny"},
              {"key": "p3", "subject": "lead", "target": "spend", "effect": "cap"}],
 "projects": [{"key": "f", "name": "F", "agents": ["lead"], "connections": ["github"], "skills": []}]}`

// The bundle an install recorded in v1 is rewritten to v2: one connections
// list with kinds, agents and projects naming connections, tool:conn: targets.
func TestTheMigrationRewritesRecordedBundlesToV2(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = beforeBundleV2
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	if _, err := d.ExecContext(ctx, `INSERT INTO installed_bundles (id, created_at, updated_at, workspace_id, created_by, name,
		schema_version, status, canonical) VALUES ($1, now(), now(), 'ws', 'u1', 'team', '0.1.0', 'installed', $2)`, id, bundleV1); err != nil {
		t.Fatal(err)
	}
	// A row already in v2 is left as it is.
	already := uuid.NewString()
	if _, err := d.ExecContext(ctx, `INSERT INTO installed_bundles (id, created_at, updated_at, workspace_id, created_by, name,
		schema_version, status, canonical) VALUES ($1, now(), now(), 'ws', 'u1', 'team-v2', '2', 'installed', $2)`, already, bundleV2); err != nil {
		t.Fatal(err)
	}
	var v2Before string
	if err := d.QueryRowContext(ctx, `SELECT canonical::text FROM installed_bundles WHERE id = $1`, already).Scan(&v2Before); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	var v2After string
	if err := d.QueryRowContext(ctx, `SELECT canonical::text FROM installed_bundles WHERE id = $1`, already).Scan(&v2After); err != nil {
		t.Fatal(err)
	}
	if v2After != v2Before {
		t.Errorf("a v2 row changed:\n got %s\nwant %s", v2After, v2Before)
	}
	var version, canonical string
	if err := d.QueryRowContext(ctx, `SELECT schema_version, canonical::text FROM installed_bundles WHERE id = $1`, id).
		Scan(&version, &canonical); err != nil {
		t.Fatal(err)
	}
	if version != "2" {
		t.Errorf("schema_version column %q", version)
	}
	var got, want any
	if err := json.Unmarshal([]byte(canonical), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(bundleV2), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("canonical\n got %s\nwant %s", canonical, bundleV2)
	}

	set := Core()
	store, err := database.NewStore(database.DialectPostgres, set.VersionTable)
	if err != nil {
		t.Fatal(err)
	}
	p, err := goose.NewProvider("", d, set.Migrations, goose.WithStore(store), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, beforeBundleV2); err != nil {
		t.Fatal(err)
	}
	var back struct {
		SchemaVersion string           `json:"schema_version"`
		MCPs          []map[string]any `json:"mcps"`
		OpenAPI       []map[string]any `json:"openapi"`
		Agents        []map[string]any `json:"agents"`
		Projects      []map[string]any `json:"projects"`
	}
	if err := d.QueryRowContext(ctx, `SELECT schema_version, canonical::text FROM installed_bundles WHERE id = $1`, id).
		Scan(&version, &canonical); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(canonical), &back); err != nil {
		t.Fatal(err)
	}
	if version != "0.1.0" || back.SchemaVersion != "0.1.0" || len(back.MCPs) != 1 || back.MCPs[0]["key"] != "github" || back.MCPs[0]["kind"] != nil ||
		len(back.OpenAPI) != 1 || back.OpenAPI[0]["key"] != "pets" {
		t.Errorf("down: %s", canonical)
	}
	lead := back.Agents[0]
	if !reflect.DeepEqual(lead["mcps"], []any{"github"}) || !reflect.DeepEqual(lead["openapi"], []any{"pets"}) || lead["connections"] != nil ||
		!reflect.DeepEqual(back.Projects[0]["mcp"], []any{"github"}) {
		t.Errorf("down agents/projects: %s", canonical)
	}
}
