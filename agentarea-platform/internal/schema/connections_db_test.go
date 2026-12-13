package schema

import (
	"context"
	"database/sql"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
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

// A connection tool's rule and live approval take the one conn: name; Down
// gives each its connection's kind back, and a name-addressed MCP rule mcp:.
func TestConnectionToolRulesTakeOneName(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = beforeConnections
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	s := seedTwoKinds(ctx, t, d)
	targets := map[string]string{
		"tool:mcp:" + s.mcp + ":push":  "tool:conn:" + s.mcp + ":push",
		"tool:openapi:" + s.api + ":*": "tool:conn:" + s.api + ":*",
		"tool:mcp:GitHub:*":            "tool:conn:GitHub:*",
		"tool:mcp:crm:create_*":        "tool:conn:crm:create_*",
		"tool:mcp:crm":                 "tool:conn:crm",
		"tool:shell":                   "tool:shell",
		"mcp:" + s.mcp:                 "mcp:" + s.mcp,
	}
	for old := range targets {
		if _, err := d.ExecContext(ctx, `INSERT INTO policies (id, subject_type, subject_id, target, effect, workspace_id, created_by)
			VALUES (gen_random_uuid(), 'workspace', $1, $2, 'allow', $1, 'u1')`, s.ws, old); err != nil {
			t.Fatal(err)
		}
	}
	approvals := map[string]string{"pending": "tool:mcp:" + s.mcp + ":push", "approved": "mcp:crm", "denied": "openapi:" + s.api + ":list"}
	for status, name := range approvals {
		if _, err := d.ExecContext(ctx, `INSERT INTO tool_call_approvals (id, workspace_id, created_by, connector, tool, policy_name, arguments,
			arguments_hash, status, reason, approvers, expires_at, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'u1', 'c', 't', $2, '{}', 'h', $3, 'r', '[]', now(), now(), now())`, s.ws, name, status); err != nil {
			t.Fatal(err)
		}
	}
	read := func(q string) map[string]bool {
		t.Helper()
		rows, err := d.QueryContext(ctx, q, s.ws)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		out := map[string]bool{}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				t.Fatal(err)
			}
			out[v] = true
		}
		return out
	}
	policies := `SELECT target FROM policies WHERE workspace_id = $1`
	held := `SELECT status || ' ' || policy_name FROM tool_call_approvals WHERE workspace_id = $1`

	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	got := read(policies)
	for _, want := range targets {
		if !got[want] {
			t.Errorf("no rule %q after the rename: %v", want, got)
		}
	}
	if got := read(held); !got["pending tool:conn:"+s.mcp+":push"] || !got["approved conn:crm"] || !got["denied openapi:"+s.api+":list"] {
		t.Errorf("approvals %v", got)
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
	got = read(policies)
	for old := range targets {
		if !got[old] {
			t.Errorf("no rule %q after Down: %v", old, got)
		}
	}
	if got := read(held); !got["pending tool:mcp:"+s.mcp+":push"] || !got["approved mcp:crm"] {
		t.Errorf("approvals after Down %v", got)
	}
}

// An agent's mcp and openapi entries become connection entries named by the
// connection's id with one allow list; an API connection's own approval rule
// follows its entry's new name. Down gives each entry its kind back.
func TestAgentToolsNameConnectionsByID(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = beforeConnections
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	s := seedTwoKinds(ctx, t, d)
	agent := uuid.NewString()
	tools := `[{"type": "code", "name": "agentarea/shell"},
		{"type": "mcp", "name": "` + s.mcp + `", "settings": {"allowed_tools": ["push", {"tool_name": "pull"}]}},
		{"type": "mcp", "name": "GitHub"},
		{"type": "openapi", "name": "petstore", "settings": {"openapi_connection_id": "` + s.api + `", "allowed_tools": ["list"], "load_mode": "searchable"}},
		{"type": "mcp", "name": "Nobody"}, "loose", {"name": "untyped"}, null]`
	if _, err := d.ExecContext(ctx, `INSERT INTO agents (id, name, status, workspace_id, created_by, slug, tools)
		VALUES ($1, 'A', 'active', $2, 'u1', 'a', $3)`, agent, s.ws, tools); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"tool:petstore", "tool:GitHub", "tool:Nobody"} {
		if _, err := d.ExecContext(ctx, `INSERT INTO policies (id, subject_type, subject_id, target, effect, workspace_id, created_by)
			VALUES (gen_random_uuid(), 'agent', $1, $3, 'approval', $2, 'u1')`, agent, s.ws, target); err != nil {
			t.Fatal(err)
		}
	}
	read := func() (got []any, targets string) {
		t.Helper()
		var raw string
		if err := d.QueryRowContext(ctx, `SELECT a.tools::text, (SELECT string_agg(p.target, ' ' ORDER BY p.target COLLATE "C") FROM policies p
			WHERE p.subject_id = a.id::text) FROM agents a WHERE a.id = $1`, agent).Scan(&raw, &targets); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatal(err)
		}
		return got, targets
	}
	decode := func(v string) []any {
		var out []any
		if err := json.Unmarshal([]byte(v), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	got, target := read()
	want := decode(`[{"type": "code", "name": "agentarea/shell"},
		{"type": "connection", "name": "` + s.mcp + `", "settings": {"allowed_tools": [{"tool_name": "push"}, {"tool_name": "pull"}]}},
		{"type": "connection", "name": "` + s.mcp + `"},
		{"type": "connection", "name": "` + s.api + `", "settings": {"allowed_tools": [{"tool_name": "list"}], "load_mode": "searchable"}},
		{"type": "connection", "name": "Nobody"}, "loose", {"name": "untyped"}, null]`)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tools\n got %v\nwant %v", got, want)
	}
	// An entry's own toggle holds each tool of its connection (ADR-0071).
	if want := sortedJoin("tool:conn:"+s.api+":*", "tool:conn:"+s.mcp+":*", "tool:conn:Nobody:*"); target != want {
		t.Errorf("approval rules %q, want %q", target, want)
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
	got, target = read()
	want = decode(`[{"type": "code", "name": "agentarea/shell"},
		{"type": "mcp", "name": "` + s.mcp + `", "settings": {"allowed_tools": [{"tool_name": "push"}, {"tool_name": "pull"}]}},
		{"type": "mcp", "name": "` + s.mcp + `"},
		{"type": "openapi", "name": "Petstore", "settings": {"openapi_connection_id": "` + s.api + `", "allowed_tools": ["list"], "load_mode": "searchable"}},
		{"type": "mcp", "name": "Nobody"}, "loose", {"name": "untyped"}, null]`)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tools after Down\n got %v\nwant %v", got, want)
	}
	// The MCP server's toggle goes back to its entry's name, which is its id.
	if want := sortedJoin("tool:Petstore", "tool:"+s.mcp, "tool:Nobody"); target != want {
		t.Errorf("approval rules after Down %q, want %q", target, want)
	}
}

// The schema holds a connection's kind: a detail row of another kind, a
// connection committed without its detail row (made so, or left so) and a
// change of kind are refused; deleting a connection deletes its detail row and
// minted auth config. An auth config a connection minted names it in one
// column, which Down splits by kind again.
func TestTheSchemaHoldsAConnectionsKind(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = beforeConnections
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	s := seedTwoKinds(ctx, t, d)
	minted := uuid.NewString()
	if _, err := d.ExecContext(ctx, `INSERT INTO mcp_auth_configs (id, workspace_id, created_by, auth_type, config, name, created_at, updated_at,
		openapi_connection_id) VALUES ($1, $2, 'u1', 'oauth2', '{}', 'minted', now(), now(), $3)`, minted, s.ws, s.api); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	var owner string
	if err := d.QueryRowContext(ctx, `SELECT connection_id::text FROM mcp_auth_configs WHERE id = $1`, minted).Scan(&owner); err != nil || owner != s.api {
		t.Fatalf("minted config's owner %q %v", owner, err)
	}

	wrong := uuid.NewString()
	if _, err := d.ExecContext(ctx, `WITH c AS (INSERT INTO connections (id, workspace_id, kind, name, created_by)
		VALUES ($1, $2, 'mcp', 'x', 'u1') RETURNING id)
		INSERT INTO openapi_connections (id, base_url) SELECT id, 'https://x' FROM c`, wrong, s.ws); err == nil {
		t.Error("an MCP connection took an API connection's detail row")
	}
	commitFails := func(what string, stmts ...string) {
		t.Helper()
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range stmts {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				_ = tx.Rollback()
				t.Fatalf("%s: the statement itself failed, not the commit: %v", what, err)
			}
		}
		if err := tx.Commit(); err == nil {
			t.Errorf("%s was committed", what)
		}
	}
	commitFails("a connection with no detail row",
		`INSERT INTO connections (id, workspace_id, kind, name, created_by) VALUES ('`+uuid.NewString()+`', '`+s.ws+`', 'openapi', 'y', 'u1')`)
	commitFails("a connection whose detail row was deleted", `DELETE FROM mcp_server_instances WHERE id = '`+s.mcp+`'`)
	if _, err := d.ExecContext(ctx, `UPDATE connections SET kind = 'openapi' WHERE id = $1`, s.mcp); err == nil {
		t.Error("a connection changed its kind away from its detail row")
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
	var api sql.NullString
	if err := d.QueryRowContext(ctx, `SELECT openapi_connection_id::text FROM mcp_auth_configs WHERE id = $1 AND mcp_instance_id IS NULL`, minted).
		Scan(&api); err != nil || api.String != s.api {
		t.Errorf("owner after Down %v %v", api, err)
	}

	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ExecContext(ctx, `DELETE FROM connections WHERE id = $1`, s.api); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := d.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM mcp_auth_configs WHERE id = $1)
		+ (SELECT count(*) FROM openapi_connections WHERE id = $2)`, minted, s.api).Scan(&left); err != nil || left != 0 {
		t.Errorf("deleting the connection left its detail row or minted config (%d, %v)", left, err)
	}
}

// A run still going keeps its policy in its task's governance snapshot: its
// tool names take the one name, every key keeps its place, and a finished
// task is left as it was. Down gives each name its connection's kind back.
func TestRunningTasksSnapshotsTakeOneName(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = beforeConnections
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	s := seedTwoKinds(ctx, t, d)
	agent := uuid.NewString()
	if _, err := d.ExecContext(ctx, `INSERT INTO agents (id, name, status, workspace_id, created_by, slug, tools)
		VALUES ($1, 'A', 'active', $2, 'u1', 'a', '[]')`, agent, s.ws); err != nil {
		t.Fatal(err)
	}
	snapshot := func(mcp, api string) string {
		return `{"trace":"t1","governance_snapshot":{"requested_policy":{"tools":{"allowed":null,"denied":["` + mcp + `crm:create_*"]}},` +
			`"effective_policy":{"tools":{"allowed":["` + api + s.api + `:list","shell"],"denied":["` + mcp + `crm:create_*"]},` +
			`"approval":{"escalation_rules":["` + mcp + s.mcp + `:push"],"approvers_by_tool":{"` + mcp + s.mcp + `:push":["user:a"]}}},` +
			`"limit_ceilings":{"b":"1","a":"2"},"revision":2},"z":"mcp:kept"}`
	}
	old, renamed := snapshot("mcp:", "openapi:"), snapshot("conn:", "conn:")
	running, done := uuid.NewString(), uuid.NewString()
	for id, status := range map[string]string{running: "blocked", done: "completed"} {
		if _, err := d.ExecContext(ctx, `INSERT INTO tasks (id, agent_id, description, status, task_metadata, workspace_id, created_by)
			VALUES ($1, $2, 'd', $3, $4, $5, 'u1')`, id, agent, status, old, s.ws); err != nil {
			t.Fatal(err)
		}
	}
	read := func(id string) string {
		t.Helper()
		var v string
		if err := d.QueryRowContext(ctx, `SELECT regexp_replace(task_metadata::text, '\s', '', 'g') FROM tasks WHERE id = $1`, id).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	if got := read(running); got != renamed {
		t.Errorf("running task\n got %s\nwant %s", got, renamed)
	}
	if got := read(done); got != old {
		t.Errorf("finished task changed: %s", got)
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
	if got := read(running); got != old {
		t.Errorf("running task after Down\n got %s\nwant %s", got, old)
	}
}

func sortedJoin(s ...string) string {
	slices.Sort(s)
	return strings.Join(s, " ")
}
