package schema

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// The built-in assistant of a workspace that exists already can build apps; an
// agent somebody made, and an assistant kept from connections, change nothing.
func TestExistingAssistantsGetTheAppsToolset(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = 43
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	const about = "The workspace's own assistant: it works with agents, tasks, connections, skills, triggers and files on this platform."
	cases := []struct {
		name, description, tools, want string
		versions                       int
	}{
		{"AgentArea", about, `[{"name":"agentarea/connections","type":"code"}]`,
			`[{"name":"agentarea/connections","type":"code"},{"name":"agentarea/apps","type":"code"}]`, 2},
		{"AgentArea", about, `[{"name":"agentarea/runs","type":"code"}]`, `[{"name":"agentarea/runs","type":"code"}]`, 1},
		{"Builder", "mine", `[{"name":"agentarea/connections","type":"code"}]`, `[{"name":"agentarea/connections","type":"code"}]`, 1},
	}
	ids := make([]string, len(cases))
	for i, tc := range cases {
		ids[i] = uuid.NewString()
		ws := "ws-" + ids[i][:8]
		if _, err := d.ExecContext(ctx, `INSERT INTO agents (id, name, description, status, workspace_id, created_by, slug, tools)
			VALUES ($1, $2, $3, 'active', $4, 'u1', 'a', $5)`, ids[i], tc.name, tc.description, ws, tc.tools); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, `INSERT INTO agent_versions (id, workspace_id, agent_id, number, spec, origin, created_by, created_at)
			VALUES (gen_random_uuid(), $1, $2, 1, jsonb_build_object('instruction', 'do it', 'tools', $3::jsonb), 'create', 'u1', now())`, ws, ids[i], tc.tools); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	for i, tc := range cases {
		var row, version bool
		var versions int
		if err := d.QueryRowContext(ctx, `SELECT a.tools::jsonb = $2::jsonb, v.spec = jsonb_build_object('instruction', 'do it', 'tools', $2::jsonb), v.number
			FROM agents a JOIN LATERAL (SELECT * FROM agent_versions WHERE agent_id = a.id ORDER BY number DESC LIMIT 1) v ON true
			WHERE a.id = $1`, ids[i], tc.want).Scan(&row, &version, &versions); err != nil {
			t.Fatal(err)
		}
		if !row || !version || versions != tc.versions {
			t.Errorf("%s %s: tools as wanted %v, version as wanted %v, %d versions", tc.name, tc.tools, row, version, versions)
		}
	}
}
