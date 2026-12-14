package schema

import (
	"context"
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
	snapshot := func(mcp, api string) string {
		return `{"trace":"t1","governance_snapshot":{"requested_policy":{"tools":{"allowed":null,"denied":["` + mcp + `crm:create_*"]}},` +
			`"effective_policy":{"tools":{"allowed":["` + api + `pets:list","shell"],"denied":["` + mcp + `crm:create_*"]},` +
			`"approval":{"escalation_rules":["` + mcp + conn + `:push"],"approvers_by_tool":{"` + mcp + conn + `:push":["user:a"]}}},` +
			`"limit_ceilings":{"b":"1","a":"2"},"revision":2},"z":"mcp:kept"}`
	}
	old, renamed := snapshot("mcp:", "openapi:"), snapshot("conn:", "conn:")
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
