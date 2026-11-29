package schema

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// freshDB is an empty database next to AGENTAREA_DB_TEST_URL's, dropped after the test.
func freshDB(t *testing.T) *sql.DB {
	t.Helper()
	raw := os.Getenv("AGENTAREA_DB_TEST_URL")
	if raw == "" {
		t.Skip("AGENTAREA_DB_TEST_URL is not set")
	}
	ctx := context.Background()
	admin, err := Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close() }()
	name := "aa_schema_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(raw)
	u.Path = "/" + name
	d, err := Open(u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = d.Close()
		if a, err := Open(raw); err == nil {
			_, _ = a.ExecContext(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
			_ = a.Close()
		}
	})
	return d
}

// A trigger whose creator had already left kept firing before removals carried a choice:
// the migration marks it kept, and leaves the owner's and members' triggers unmarked.
func TestTheMigrationKeepsTriggersOfCreatorsWhoAlreadyLeft(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = 12
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	ws := uuid.NewString()
	triggers := map[string]string{"owner": uuid.NewString(), "member": uuid.NewString(), "gone": uuid.NewString()}
	if _, err := d.ExecContext(ctx, `INSERT INTO workspaces (id, name, owner_user_id, slug) VALUES ($1, 'W', 'owner', 'w')`, ws); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ExecContext(ctx, `INSERT INTO workspace_memberships (id, workspace_id, user_id, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'member', now(), now())`, ws); err != nil {
		t.Fatal(err)
	}
	for by, id := range triggers {
		if _, err := d.ExecContext(ctx, `INSERT INTO triggers (id, name, description, agent_id, trigger_type, is_active, task_parameters,
			conditions, failure_threshold, consecutive_failures, workspace_id, created_by)
			VALUES ($1, 't', '', gen_random_uuid(), 'cron', true, '{}', '{}', 5, 0, $2, $3)`, id, ws, by); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	for by, id := range triggers {
		var kept bool
		var keptBy sql.NullString
		if err := d.QueryRowContext(ctx, `SELECT kept_at IS NOT NULL, kept_by FROM triggers WHERE id = $1`, id).Scan(&kept, &keptBy); err != nil {
			t.Fatal(err)
		}
		if want := by == "gone"; kept != want || keptBy.Valid {
			t.Errorf("%s's trigger: kept %v by %v, want kept %v by nobody", by, kept, keptBy, want)
		}
	}
}
