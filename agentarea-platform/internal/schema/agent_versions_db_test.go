package schema

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

// 00033 gives every agent a first version holding what it has: its skills at
// their newest version and the targets its tools are held for.
func TestExistingAgentsGetAFirstVersion(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = 32
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	ws, agent, bare, skill, newest := "ws-"+uuid.NewString()[:8], uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO agents (id, name, status, workspace_id, created_by, slug, instruction, tools, planning)
		VALUES ($1, 'A', 'active', $2, 'u1', 'a', 'do it', '[{"name":"agentarea/web","type":"code"}]', true)`, agent, ws)
	exec(`INSERT INTO agents (id, name, status, workspace_id, created_by, slug, tools) VALUES ($1, 'B', 'archived', $2, 'u2', 'b', '{}')`, bare, ws)
	exec(`INSERT INTO skills (id, name, workspace_id, created_by, slug) VALUES ($1, 'PDF', $2, 'u1', 'pdf')`, skill, ws)
	exec(`INSERT INTO skill_versions (id, skill_id, s3_path, reason, workspace_id, created_by, created_at)
		VALUES (gen_random_uuid(), $1, 'old', 'create', $3, 'u1', now() - interval '1 day'), ($2, $1, 'new', 'edit', $3, 'u1', now())`, skill, newest, ws)
	exec(`INSERT INTO agent_skills (agent_id, skill_id) VALUES ($1, $2)`, agent, skill)
	exec(`INSERT INTO policies (id, subject_type, subject_id, target, effect, enabled, workspace_id, created_by) VALUES
		(gen_random_uuid(), 'agent', $1, 'tool:web', 'approval', true, $2, 'u1'),
		(gen_random_uuid(), 'agent', $1, 'tool:shell', 'approval', false, $2, 'u1')`, agent, ws)

	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	read := func(id string) (spec map[string]any, by string) {
		t.Helper()
		var raw []byte
		if err := d.QueryRowContext(ctx, `SELECT spec, created_by FROM agent_versions WHERE agent_id = $1 AND number = 1 AND origin = 'migration'`, id).Scan(&raw, &by); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &spec); err != nil {
			t.Fatal(err)
		}
		return spec, by
	}
	spec, by := read(agent)
	for key, want := range map[string]any{
		"instruction": "do it", "planning": true, "model_id": nil, "approvals": []any{"tool:web"},
		"tools":  []any{map[string]any{"name": "agentarea/web", "type": "code"}},
		"skills": []any{map[string]any{"id": skill, "name": "PDF", "version_id": newest}},
	} {
		if !reflect.DeepEqual(spec[key], want) {
			t.Errorf("%s = %v, want %v", key, spec[key], want)
		}
	}
	if spec, by2 := read(bare); by != "u1" || by2 != "u2" || !reflect.DeepEqual(spec["tools"], []any{}) || !reflect.DeepEqual(spec["skills"], []any{}) {
		t.Errorf("an agent with nothing attached: %v by %s", spec, by2)
	}
}
