package schema

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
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

// A v2 row whose project links an API connection, which v1 cannot hold.
const bundleV2Linked = `{"schema_version": "2", "name": "team-v2", "description": "", "setup": [],
 "connections": [
   {"kind": "mcp", "key": "github", "name": "GitHub", "catalog": "io.github/github"},
   {"kind": "openapi", "key": "pets", "name": "Petstore", "base_url": "https://pets.test", "spec_url": "https://pets.test/spec"}],
 "agents": [{"key": "lead", "name": "Lead", "connections": ["github", "pets"], "skills": []},
            {"key": "plain", "name": "Plain", "connections": ["github"], "skills": []}],
 "policies": [],
 "projects": [{"key": "f", "name": "F", "agents": ["lead"], "connections": ["github", "pets"], "skills": []}]}`

// What the v1 server recorded: every entity with a fingerprint of its v1 spec.
const resultV1 = `{"bundle_name": "team", "installed_bundle_id": null, "setup_values": {}, "entities": [
 {"kind": "mcp", "key": "github", "name": "GitHub", "action": "created", "id": "m1", "detail": null, "fingerprint": "fm"},
 {"kind": "openapi", "key": "pets", "name": "Petstore", "action": "created", "id": "o1", "detail": null, "fingerprint": "fo"},
 {"kind": "agent", "key": "lead", "name": "Lead", "action": "created", "id": "a1", "detail": null, "fingerprint": "fa"},
 {"kind": "policy", "key": "p1", "name": "p1", "action": "created", "id": "r1", "detail": null, "fingerprint": "fp"},
 {"kind": "project", "key": "f", "name": "F", "action": "created", "id": "f1", "detail": null, "fingerprint": "ff"}]}`

// The bundle an install recorded in v1 is rewritten to v2: one connections
// list with kinds, agents and projects naming connections, tool:conn: targets.
// The fingerprints of its agents, policies and projects are cleared.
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
		schema_version, status, canonical, install_result) VALUES ($1, now(), now(), 'ws', 'u1', 'team', '0.1.0', 'installed', $2, $3)`,
		id, bundleV1, resultV1); err != nil {
		t.Fatal(err)
	}
	// A row already in v2 is left as it is.
	already := uuid.NewString()
	if _, err := d.ExecContext(ctx, `INSERT INTO installed_bundles (id, created_at, updated_at, workspace_id, created_by, name,
		schema_version, status, canonical) VALUES ($1, now(), now(), 'ws', 'u1', 'team-v2', '2', 'installed', $2)`, already, bundleV2Linked); err != nil {
		t.Fatal(err)
	}
	// Lists that are null read as empty.
	nulls := uuid.NewString()
	if _, err := d.ExecContext(ctx, `INSERT INTO installed_bundles (id, created_at, updated_at, workspace_id, created_by, name,
		schema_version, status, canonical, install_result) VALUES ($1, now(), now(), 'ws', 'u1', 'nulls', '0.1.0', 'installed', $2, '{"entities": null}')`,
		nulls, `{"schema_version": "0.1.0", "name": "nulls", "mcps": null, "openapi": null, "agents": [{"key": "a", "mcps": null}], "policies": null, "projects": null}`); err != nil {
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
	var fingerprints string
	if err := d.QueryRowContext(ctx, `SELECT jsonb_object_agg(e ->> 'kind', e -> 'fingerprint')::text
		FROM installed_bundles, jsonb_array_elements(install_result -> 'entities') e WHERE id = $1`, id).Scan(&fingerprints); err != nil {
		t.Fatal(err)
	}
	var fps, wantFps any
	_ = json.Unmarshal([]byte(fingerprints), &fps)
	_ = json.Unmarshal([]byte(`{"mcp": "fm", "openapi": "fo", "agent": null, "policy": null, "project": null}`), &wantFps)
	if !reflect.DeepEqual(fps, wantFps) {
		t.Errorf("fingerprints %s", fingerprints)
	}
	var nullsAfter string
	if err := d.QueryRowContext(ctx, `SELECT canonical::text FROM installed_bundles WHERE id = $1`, nulls).Scan(&nullsAfter); err != nil {
		t.Fatal(err)
	}
	var gotNulls, wantNulls any
	_ = json.Unmarshal([]byte(nullsAfter), &gotNulls)
	_ = json.Unmarshal([]byte(`{"schema_version": "2", "name": "nulls", "connections": [], "agents": [{"key": "a", "connections": []}],
		"policies": [], "projects": []}`), &wantNulls)
	if !reflect.DeepEqual(gotNulls, wantNulls) {
		t.Errorf("null lists: %s", nullsAfter)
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
	// An agent without API connections gets no openapi; a project keeps its
	// MCP servers, and its API connection is dropped.
	if _, has := back.Agents[1]["openapi"]; has {
		t.Errorf("down plain agent: %s", canonical)
	}
	if err := d.QueryRowContext(ctx, `SELECT canonical::text FROM installed_bundles WHERE id = $1`, already).Scan(&canonical); err != nil {
		t.Fatal(err)
	}
	back.Projects = nil
	if err := json.Unmarshal([]byte(canonical), &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Projects[0]["mcp"], []any{"github"}) || back.Projects[0]["connections"] != nil {
		t.Errorf("down project: %s", canonical)
	}
}

// An MCP server and an API connection under one key cannot both be kept in
// v2: the migration refuses and names the install.
func TestTheMigrationRefusesAKeyOfBothKinds(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = beforeBundleV2
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ExecContext(ctx, `INSERT INTO installed_bundles (id, created_at, updated_at, workspace_id, created_by, name,
		schema_version, status, canonical) VALUES ($1, now(), now(), 'ws', 'u1', 'clash', '0.1.0', 'installed', $2)`, uuid.NewString(),
		`{"schema_version": "0.1.0", "name": "clash", "mcps": [{"key": "crm"}], "openapi": [{"key": "crm"}]}`); err != nil {
		t.Fatal(err)
	}
	err := Migrate(ctx, d, Core())
	if err == nil || !strings.Contains(err.Error(), "clash") || !strings.Contains(err.Error(), "crm") || !strings.Contains(err.Error(), "renamed_from") {
		t.Fatalf("migrate = %v", err)
	}
}
