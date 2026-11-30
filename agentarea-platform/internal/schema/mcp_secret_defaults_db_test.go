package schema

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

// A secret's default stored on a spec is dropped; other entries and specs stay as they were.
func TestTheMigrationDropsSecretDefaultsFromSpecs(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = 13
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	specs := map[string]string{
		"leaky": `[{"name":"API_KEY","isSecret":true,"default":"hunter2"},{"name":"REGION","default":"eu"}]`,
		"clean": `[{"name":"REGION","isSecret":false,"default":"eu"}]`,
	}
	ids := map[string]string{}
	for name, env := range specs {
		ids[name] = uuid.NewString()
		if _, err := d.ExecContext(ctx, `INSERT INTO mcp_servers (id, name, description, version, tags, status, is_public,
			env_schema, workspace_id, created_by, slug) VALUES ($1, $2, '', '1', '[]', 'draft', false, $3, 'ws', 'u', $2)`,
			ids[name], name, env); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"leaky": `[{"name":"API_KEY","isSecret":true},{"name":"REGION","default":"eu"}]`,
		"clean": specs["clean"],
	}
	for name, id := range ids {
		var raw string
		if err := d.QueryRowContext(ctx, `SELECT env_schema::text FROM mcp_servers WHERE id = $1`, id).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var got, exp any
		_ = json.Unmarshal([]byte(raw), &got)
		_ = json.Unmarshal([]byte(want[name]), &exp)
		if !reflect.DeepEqual(got, exp) {
			t.Errorf("%s: env_schema = %s", name, raw)
		}
	}
}
