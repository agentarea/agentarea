package schema

import (
	"context"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
)

// beforeLeftovers is the last migration before 00027.
const beforeLeftovers = 26

// A run started before 00025 could still write per-kind tool names after it.
// 00027 renames them as 00025 did, leaves finished work and other names as
// they are, and changes nothing when it runs again (ADR-0071).
func TestLeftoverPerKindToolNamesTakeOneName(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = beforeLeftovers
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	ws, conn, agent := "ws-"+uuid.NewString()[:8], uuid.NewString(), uuid.NewString()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	targets := map[string]string{
		"tool:mcp:" + conn + ":push": "tool:conn:" + conn + ":push",
		"tool:openapi:pets:*":        "tool:conn:pets:*",
		"tool:conn:crm:create_*":     "tool:conn:crm:create_*",
		"tool:shell":                 "tool:shell",
		"mcp:" + conn:                "mcp:" + conn,
	}
	for old := range targets {
		exec(`INSERT INTO policies (id, subject_type, subject_id, target, effect, workspace_id, created_by)
			VALUES (gen_random_uuid(), 'workspace', $1, $2, 'allow', $1, 'u1')`, ws, old)
	}
	approvals := map[string]string{"pending": "tool:mcp:" + conn + ":push", "approved": "openapi:pets:list", "denied": "mcp:crm:send"}
	for status, name := range approvals {
		exec(`INSERT INTO tool_call_approvals (id, workspace_id, created_by, connector, tool, policy_name, arguments,
			arguments_hash, status, reason, approvers, expires_at, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'u1', 'c', 't', $2, '{}', 'h', $3, 'r', '[]', now(), now(), now())`, ws, name, status)
	}
	exec(`INSERT INTO agents (id, name, status, workspace_id, created_by, slug, tools) VALUES ($1, 'A', 'active', $2, 'u1', 'a', '[]')`, agent, ws)
	// approvers_by_tool holding both the per-kind and the conn: key merges into one key at the
	// first one's place, approvers unioned, conn:'s first.
	snapshot := func(mcp, api, approvers string) string {
		return `{"trace":"t1","governance_snapshot":{"requested_policy":{"tools":{"allowed":null,"denied":["` + mcp + `crm:create_*"]}},` +
			`"effective_policy":{"tools":{"allowed":["` + api + `pets:list","shell"],"denied":["` + mcp + `crm:create_*"]},` +
			`"approval":{"escalation_rules":["` + mcp + conn + `:push"],"approvers_by_tool":{` + approvers + `}}},` +
			`"limit_ceilings":{"b":"1","a":"2"},"revision":2},"z":"mcp:kept"}`
	}
	old := snapshot("mcp:", "openapi:", `"conn:`+conn+`:push":["user:b","user:a"],"shell":["user:z"],"mcp:`+conn+`:push":["user:a","user:c"],"openapi:pets:list":null`)
	renamed := snapshot("conn:", "conn:", `"conn:`+conn+`:push":["user:b","user:a","user:c"],"shell":["user:z"],"conn:pets:list":null`)
	running, done := uuid.NewString(), uuid.NewString()
	for id, status := range map[string]string{running: "running", done: "failed"} {
		exec(`INSERT INTO tasks (id, agent_id, description, status, task_metadata, workspace_id, created_by)
			VALUES ($1, $2, 'd', $3, $4, $5, 'u1')`, id, agent, status, old, ws)
	}
	read := func(q string, args ...any) map[string]bool {
		t.Helper()
		rows, err := d.QueryContext(ctx, q, args...)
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
	task := `SELECT regexp_replace(task_metadata::text, '\s', '', 'g') FROM tasks WHERE id = $1`
	check := func(when string) {
		t.Helper()
		got := read(`SELECT target FROM policies WHERE workspace_id = $1`, ws)
		for _, want := range targets {
			if !got[want] {
				t.Errorf("%s: no rule %q: %v", when, want, got)
			}
		}
		if got := read(`SELECT status || ' ' || policy_name FROM tool_call_approvals WHERE workspace_id = $1`, ws); len(got) != 3 ||
			!got["pending tool:conn:"+conn+":push"] || !got["approved conn:pets:list"] || !got["denied mcp:crm:send"] {
			t.Errorf("%s: approvals %v", when, got)
		}
		if got := read(task, running); !got[renamed] {
			t.Errorf("%s: running task\n got %v\nwant %s", when, got, renamed)
		}
		if got := read(task, done); !got[old] {
			t.Errorf("%s: finished task changed: %v", when, got)
		}
	}

	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	check("up")

	set := Core()
	store, err := database.NewStore(database.DialectPostgres, set.VersionTable)
	if err != nil {
		t.Fatal(err)
	}
	p, err := goose.NewProvider("", d, set.Migrations, goose.WithStore(store), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, beforeLeftovers); err != nil {
		t.Fatal(err)
	}
	check("down")
	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	check("up again")
}

// The toolsets follow the connections: agentarea/openapi_connections becomes
// agentarea/connections and agentarea/mcp_servers gains it, on agents and on
// clients, once; a method stays off only where every source had it off, and a
// deny or approval rule on those tools holds for the connections tool too,
// while an allow rule is not carried over (ADR-0071).
func TestPlatformToolsetsMoveToConnections(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = beforeLeftovers
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	ws := "ws-" + uuid.NewString()[:8]
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	oa := `{"type":"code","name":"agentarea/openapi_connections"}`
	shell := `{"type":"code","name":"agentarea/shell"}`
	conns := `{"type":"code","name":"agentarea/connections"}`
	mcpOff := `{"type":"code","name":"mcp_servers","settings":{"disabled_methods":["delete_instance","list_specs"]}}`
	agents := map[string][2]string{
		"renamed":    {`[` + oa + `,` + shell + `]`, `[` + conns + `,` + shell + `]`},
		"gains":      {`[` + mcpOff + `]`, `[` + mcpOff + `,{"type":"code","name":"agentarea/connections","settings":{"disabled_methods":["delete"]}}]`},
		"both":       {`[{"type":"code","name":"openapi_connections","settings":{"disabled_methods":["delete"]}},{"type":"code","name":"agentarea/mcp_servers","settings":{"disabled_methods":["delete_instance","verify"]}}]`, `[{"type":"code","name":"agentarea/connections","settings":{"disabled_methods":["delete"]}},{"type":"code","name":"agentarea/mcp_servers","settings":{"disabled_methods":["delete_instance","verify"]}}]`},
		"deduped":    {`[` + conns + `,` + oa + `]`, `[` + conns + `]`},
		"has-both":   {`[{"type":"code","name":"agentarea/mcp_servers"},` + conns + `]`, `[{"type":"code","name":"agentarea/mcp_servers"},` + conns + `]`},
		"unrelated":  {`[` + shell + `, "loose", {"name": "untyped"}, null]`, `[` + shell + `, "loose", {"name": "untyped"}, null]`},
		"odd":        {`[` + oa + `, "loose", null]`, `[` + conns + `, "loose", null]`},
		"not-a-list": {`null`, `null`},
	}
	for slug, tools := range agents {
		exec(`INSERT INTO agents (id, name, status, workspace_id, created_by, slug, tools) VALUES (gen_random_uuid(), $1, 'active', $2, 'u1', $1, $3)`,
			slug, ws, tools[0])
	}
	client := func(name string, toolsets map[string]any) {
		t.Helper()
		id := uuid.NewString()
		exec(`INSERT INTO clients (id, created_at, updated_at, workspace_id, created_by, name) VALUES ($1, now(), now(), $2, 'u1', $3)`, id, ws, name)
		for ts, off := range toolsets {
			exec(`INSERT INTO client_platform_toolsets (client_id, toolset, disabled_methods) VALUES ($1, $2, $3)`, id, ts, off)
		}
	}
	client("mixed", map[string]any{"agentarea/openapi_connections": nil, "agentarea/mcp_servers": `["verify"]`})
	client("has", map[string]any{"agentarea/connections": `["list"]`, "agentarea/mcp_servers": nil})
	rules := map[string]string{
		"a1 deny tool:openapi_connections_delete":        "a1 deny tool:connections_delete",
		"a2 approval tool:agentarea/mcp_servers":         "a2 approval tool:agentarea/connections",
		"a3 deny tool:mcp_servers_delete_instance":       "a3 deny tool:connections_delete",
		"a4 deny tool:mcp_servers_*":                     "a4 deny tool:connections_*",
		"a5 deny tool:mcp_servers_list_specs":            "",
		"a6 approval tool:agentarea/openapi_connections": "a6 approval tool:agentarea/connections",
		"a7 allow tool:openapi_connections_list":         "",
		"a8 allow tool:agentarea/mcp_servers":            "",
		"a9 allow tool:mcp_servers_verify":               "",
	}
	for rule := range rules {
		f := strings.Fields(rule)
		exec(`INSERT INTO policies (id, subject_type, subject_id, target, effect, workspace_id, created_by)
			VALUES (gen_random_uuid(), 'agent', $1, $2, $3, $4, 'u1')`, f[0], f[2], f[1], ws)
	}
	list := func(q string) []string {
		t.Helper()
		rows, err := d.QueryContext(ctx, q, ws)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		var out []string
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				t.Fatal(err)
			}
			out = append(out, v)
		}
		return out
	}
	check := func(when string) {
		t.Helper()
		for slug, tools := range agents {
			var same bool
			if err := d.QueryRowContext(ctx, `SELECT coalesce(tools::jsonb = $3::jsonb, $3 = 'null') FROM agents WHERE workspace_id = $1 AND slug = $2`,
				ws, slug, tools[1]).Scan(&same); err != nil || !same {
				got := list(`SELECT slug || ' ' || coalesce(tools::text, 'NULL') FROM agents WHERE workspace_id = $1`)
				t.Errorf("%s: agent %s: want %s; agents %v (%v)", when, slug, tools[1], got, err)
			}
		}
		got := strings.Join(list(`SELECT c.name || ' ' || l.toolset || ' ' || coalesce(l.disabled_methods::text, 'NULL')
			FROM client_platform_toolsets l JOIN clients c ON c.id = l.client_id WHERE c.workspace_id = $1 ORDER BY 1`), "; ")
		if want := `has agentarea/connections ["list"]; has agentarea/mcp_servers NULL; mixed agentarea/connections NULL; mixed agentarea/mcp_servers ["verify"]`; got != want {
			t.Errorf("%s: client toolsets\n got %s\nwant %s", when, got, want)
		}
		var want []string
		for old, added := range rules {
			if !strings.Contains(old, "openapi_connections") || added == "" {
				want = append(want, old)
			}
			if added != "" {
				want = append(want, added)
			}
		}
		sort.Strings(want)
		if got := list(`SELECT subject_id || ' ' || effect || ' ' || target FROM policies WHERE workspace_id = $1 ORDER BY 1`); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: rules\n got %v\nwant %v", when, got, want)
		}
	}

	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	check("up")
	set := Core()
	store, err := database.NewStore(database.DialectPostgres, set.VersionTable)
	if err != nil {
		t.Fatal(err)
	}
	p, err := goose.NewProvider("", d, set.Migrations, goose.WithStore(store), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, beforeLeftovers); err != nil {
		t.Fatal(err)
	}
	check("down")
	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	check("up again")
}
