package schema

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
)

const beforeConnections = 24

// seedTwoKinds writes, before the connections migration, one MCP instance and
// one API connection with a client and a folder bound to them.
type seededKinds struct{ ws, mcp, api, client, project, auth string }

func seedTwoKinds(ctx context.Context, t *testing.T, d *sql.DB) seededKinds {
	t.Helper()
	s := seededKinds{ws: "ws-" + uuid.NewString()[:8], mcp: uuid.NewString(), api: uuid.NewString(),
		client: uuid.NewString(), project: uuid.NewString(), auth: uuid.NewString()}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO mcp_auth_configs (id, workspace_id, created_by, auth_type, config, name, created_at, updated_at)
			VALUES ($1, $2, 'u1', 'api_key', '{}', 'key', now(), now())`, []any{s.auth, s.ws}},
		{`INSERT INTO mcp_server_instances (id, server_spec_id, name, description, workspace_id, created_by, transport,
			managed_by, auth_config_id, cost, last_dispatch, json_spec)
			VALUES ($1, 'spec', 'GitHub', 'repos', $2, 'u1', 'url', NULL, $3, '{"source":"free"}', '{"status":"ok"}', '{"url":"https://gh"}')`,
			[]any{s.mcp, s.ws, s.auth}},
		{`INSERT INTO openapi_connections (id, workspace_id, created_by, name, description, base_url, last_dispatch, cost, available_tools)
			VALUES ($1, $2, 'u2', 'Petstore', 'pets', 'https://pets.test', '{"status":"ok"}', '{"source":"spec"}', '[{"name":"list"}]')`,
			[]any{s.api, s.ws}},
		{`INSERT INTO clients (id, created_at, updated_at, workspace_id, created_by, name, kind, allow_domains, sandbox)
			VALUES ($1, now(), now(), $2, 'u1', 'Desk', 'mcp', '[]', true)`, []any{s.client, s.ws}},
		{`INSERT INTO client_mcp_instances (client_id, mcp_instance_id, namespace_prefix, allowed_tools) VALUES ($1, $2, 'gh', '["a"]')`,
			[]any{s.client, s.mcp}},
		{`INSERT INTO client_openapi_connections (client_id, openapi_connection_id, allowed_tools) VALUES ($1, $2, '["list"]')`,
			[]any{s.client, s.api}},
		{`INSERT INTO projects (id, workspace_id, created_by, name, created_at, updated_at) VALUES ($1, $2, 'u1', 'F', now(), now())`,
			[]any{s.project, s.ws}},
		{`INSERT INTO project_mcp_instances (project_id, mcp_instance_id) VALUES ($1, $2)`, []any{s.project, s.mcp}},
	} {
		if _, err := d.ExecContext(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%v: %s", err, q.sql)
		}
	}
	return s
}

// Both kinds become connections under their own ids with the columns that
// moved up, keep their detail rows, and the client and folder keep their
// bindings; deleting a connection takes its detail row and bindings with it.
func TestTheMigrationMakesInstancesAndAPIConnectionsOneConnection(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = beforeConnections
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	s := seedTwoKinds(ctx, t, d)
	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}

	type row struct {
		kind, name, desc, by string
		auth                 sql.NullString
		cost, last           string
	}
	read := func(id string) row {
		t.Helper()
		var r row
		if err := d.QueryRowContext(ctx, `SELECT kind, name, description, created_by, auth_config_id::text, cost::text, last_dispatch::text
			FROM connections WHERE id = $1 AND workspace_id = $2`, id, s.ws).
			Scan(&r.kind, &r.name, &r.desc, &r.by, &r.auth, &r.cost, &r.last); err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := read(s.mcp); r.kind != "mcp" || r.name != "GitHub" || r.desc != "repos" || r.by != "u1" || r.auth.String != s.auth ||
		r.cost != `{"source": "free"}` || r.last != `{"status": "ok"}` {
		t.Errorf("mcp connection %+v", r)
	}
	if r := read(s.api); r.kind != "openapi" || r.name != "Petstore" || r.desc != "pets" || r.by != "u2" || r.auth.Valid ||
		r.cost != `{"source": "spec"}` || r.last != `{"status": "ok"}` {
		t.Errorf("api connection %+v", r)
	}
	var spec, base string
	if err := d.QueryRowContext(ctx, `SELECT json_spec->>'url' FROM mcp_server_instances WHERE id = $1`, s.mcp).Scan(&spec); err != nil || spec != "https://gh" {
		t.Errorf("mcp detail kept: %q %v", spec, err)
	}
	if err := d.QueryRowContext(ctx, `SELECT base_url FROM openapi_connections WHERE id = $1`, s.api).Scan(&base); err != nil || base != "https://pets.test" {
		t.Errorf("api detail kept: %q %v", base, err)
	}
	for _, gone := range []string{"mcp_server_instances.workspace_id", "openapi_connections.name", "mcp_server_instances.last_dispatch"} {
		var n int
		if err := d.QueryRowContext(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name || '.' || column_name = $1`, gone).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s still there (%d, %v)", gone, n, err)
		}
	}

	bindings := func(q string, args ...any) map[string]string {
		t.Helper()
		rows, err := d.QueryContext(ctx, q, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		out := map[string]string{}
		for rows.Next() {
			var id, v string
			if err := rows.Scan(&id, &v); err != nil {
				t.Fatal(err)
			}
			out[id] = v
		}
		return out
	}
	clientQ := `SELECT connection_id::text, coalesce(namespace_prefix, '') || allowed_tools::text FROM client_connections WHERE client_id = $1`
	if got := bindings(clientQ, s.client); len(got) != 2 || got[s.mcp] != `gh["a"]` || got[s.api] != `["list"]` {
		t.Errorf("client bindings %v", got)
	}
	projectQ := `SELECT connection_id::text, '' FROM project_connections WHERE project_id = $1`
	if got := bindings(projectQ, s.project); len(got) != 1 || got[s.mcp] != "" {
		t.Errorf("folder bindings %v", got)
	}
	for _, old := range []string{"client_mcp_instances", "client_openapi_connections", "project_mcp_instances"} {
		var exists bool
		if err := d.QueryRowContext(ctx, `SELECT to_regclass('public.' || $1) IS NOT NULL`, old).Scan(&exists); err != nil || exists {
			t.Errorf("%s still exists (%v)", old, err)
		}
	}

	if _, err := d.ExecContext(ctx, `DELETE FROM connections WHERE id = $1`, s.mcp); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := d.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM mcp_server_instances WHERE id = $1)
		+ (SELECT count(*) FROM client_connections WHERE connection_id = $1)
		+ (SELECT count(*) FROM project_connections WHERE connection_id = $1)`, s.mcp).Scan(&left); err != nil || left != 0 {
		t.Errorf("deleting a connection left %d rows (%v)", left, err)
	}
}

// Down puts each kind's columns and bindings back where they were.
func TestTheConnectionsMigrationGoesDown(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = beforeConnections
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	s := seedTwoKinds(ctx, t, d)
	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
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
	if _, err := p.DownTo(ctx, beforeConnections); err != nil {
		t.Fatal(err)
	}
	var name, apiName, last string
	if err := d.QueryRowContext(ctx, `SELECT name, last_dispatch::text FROM mcp_server_instances WHERE id = $1 AND workspace_id = $2`, s.mcp, s.ws).
		Scan(&name, &last); err != nil || name != "GitHub" || last != `{"status": "ok"}` {
		t.Errorf("mcp row back: %q %q %v", name, last, err)
	}
	if err := d.QueryRowContext(ctx, `SELECT name FROM openapi_connections WHERE id = $1 AND workspace_id = $2`, s.api, s.ws).
		Scan(&apiName); err != nil || apiName != "Petstore" {
		t.Errorf("api row back: %q %v", apiName, err)
	}
	var n int
	if err := d.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM client_mcp_instances WHERE client_id = $1)
		+ (SELECT count(*) FROM client_openapi_connections WHERE client_id = $1)
		+ (SELECT count(*) FROM project_mcp_instances WHERE project_id = $2)`, s.client, s.project).Scan(&n); err != nil || n != 3 {
		t.Errorf("bindings back: %d %v", n, err)
	}
}
