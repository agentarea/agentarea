package service

import (
	"context"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/schema"
)

// A v1 install in the shape migration 00026 reads: MCP servers before API
// connections, as the v1 dump listed them, and a project with MCP servers
// only, as v1 projects had.
const migratedBundle = `
schema_version: "2"
name: migrated
connections:
  - kind: mcp
    key: search
    name: Search
    json_spec: {type: url, url: "https://search.example/mcp"}
  - kind: openapi
    key: crm
    name: CRM
    base_url: https://crm.example.com
    spec_url: https://crm.example.com/openapi.json
agents:
  - {key: a, name: A, model: us-model, connections: [search, crm]}
policies:
  - {key: approve-crm, subject: a, target: "tool:conn:crm:*", effect: approval}
  - {key: approve-search, subject: a, target: "tool:conn:search:*", effect: approval}
projects:
  - {key: p, name: P, agents: [a], connections: [search]}
`

// migrationSections are 00026's Up and Down, applied to the one install id.
func migrationSections(t *testing.T, id string) (up, down string) {
	t.Helper()
	raw, err := fs.ReadFile(schema.CoreMigrations(), "00026_bundle_v2.sql")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	upAt, downAt := strings.Index(text, "-- +goose Up"), strings.Index(text, "-- +goose Down")
	only := func(sql string) string {
		const where = "WHERE b.canonical ->> 'schema_version' = "
		i := strings.LastIndex(sql, where)
		return sql[:i] + "WHERE b.id = '" + id + "' AND b.canonical ->> 'schema_version' = " + sql[i+len(where):]
	}
	return only(text[upAt:downAt]), only(text[downAt:])
}

// An install the v1 server recorded, migrated by 00026, plans the same
// bundle as unchanged: the v1 fingerprints of its agents, projects and
// policies are cleared and derived again from the v2 bundle, so a redeploy
// does not update them over edits made in the app.
func TestAMigratedInstallRedeploysUnchanged(t *testing.T) {
	b, f, ctx := newDBBundles(t)
	b.d.MCPs = &recordingMCPs{log: f.log, names: map[string]string{}, updates: map[string]catalogapi.BundleMCPUpdate{},
		stored: map[string]map[string]string{}}
	first, err := b.AnalyzeText(ctx, migratedBundle, wirejson.Object{}, BundleTarget{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := b.Install(ctx, first.Bundle, wirejson.Object{}, *first.PlanDigest, BundleTarget{})
	if err != nil {
		t.Fatal(err)
	}
	id := *res.InstalledBundleID

	raw, err := schema.Open(os.Getenv("AGENTAREA_DB_TEST_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = raw.Close() }()
	up, down := migrationSections(t, id)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := raw.ExecContext(context.Background(), sql, args...); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
	}
	// The row as the v1 server left it: a v1 bundle, and fingerprints that
	// are dumps of the v1 specs.
	exec(down)
	exec(`UPDATE installed_bundles SET install_result = jsonb_set(install_result, '{entities}',
		(SELECT jsonb_agg(CASE WHEN e ->> 'kind' IN ('agent', 'project', 'policy') THEN jsonb_set(e, '{fingerprint}', '"v1"') ELSE e END ORDER BY i)
		 FROM jsonb_array_elements(install_result -> 'entities') WITH ORDINALITY AS t(e, i))) WHERE id = $1`, id)
	var version string
	if err := raw.QueryRowContext(context.Background(), `SELECT canonical ->> 'schema_version' FROM installed_bundles WHERE id = $1`, id).
		Scan(&version); err != nil || version != "0.1.0" {
		t.Fatalf("down: %q %v", version, err)
	}
	exec(up)

	again, err := b.AnalyzeText(ctx, migratedBundle, wirejson.Object{}, BundleTarget{Into: &id})
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Blocks()) > 0 {
		t.Fatalf("blocks: %q", blockMessages(again))
	}
	kinds := map[EntityKind]bool{}
	for _, e := range again.Entities {
		kinds[e.Kind] = true
		if e.Status != StatusUnchanged {
			t.Errorf("%s:%s = %s", e.Kind, e.Key, e.Status)
		}
	}
	for _, k := range []EntityKind{KindMCP, KindOpenAPI, KindAgent, KindPolicy, KindProject} {
		if !kinds[k] {
			t.Errorf("no %s planned: %+v", k, again.Entities)
		}
	}
}

// A record with two connections under one key cannot be matched; the plan
// says so instead of guessing which one a connection of the bundle is.
func TestARecordWithASharedConnectionKeyBlocks(t *testing.T) {
	b, f, ctx := newDBBundles(t)
	b.d.MCPs = &recordingMCPs{log: f.log, names: map[string]string{}, updates: map[string]catalogapi.BundleMCPUpdate{},
		stored: map[string]map[string]string{}}
	first, err := b.AnalyzeText(ctx, migratedBundle, wirejson.Object{}, BundleTarget{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := b.Install(ctx, first.Bundle, wirejson.Object{}, *first.PlanDigest, BundleTarget{})
	if err != nil {
		t.Fatal(err)
	}
	id := *res.InstalledBundleID
	raw, err := schema.Open(os.Getenv("AGENTAREA_DB_TEST_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = raw.Close() }()
	if _, err := raw.ExecContext(context.Background(), `UPDATE installed_bundles
		SET canonical = jsonb_set(canonical, '{connections,1,key}', '"search"') WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	again, err := b.AnalyzeText(ctx, migratedBundle, wirejson.Object{}, BundleTarget{Into: &id})
	if err != nil {
		t.Fatal(err)
	}
	if blocks := blockMessages(again); len(blocks) != 1 || !strings.Contains(blocks[0], "two connections under the key 'search'") ||
		!strings.Contains(blocks[0], "renamed_from") {
		t.Fatalf("blocks = %q", blocks)
	}
}
