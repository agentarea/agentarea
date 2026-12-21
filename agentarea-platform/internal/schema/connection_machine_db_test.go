package schema

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
)

// beforeConnectionMachine is the last migration before a connection says
// where it runs (ADR-0077).
const beforeConnectionMachine = 30

// The workspace's choice to run its workloads on its machines becomes each of
// its container connections' own; a URL connection and other workspaces'
// connections stay on the platform. Down gives a workspace with a connection
// on its machines the workspace-wide choice back.
func TestTheWorkspacesMachineChoiceMovesToItsContainerConnections(t *testing.T) {
	d := freshDB(t)
	ctx := context.Background()
	before := Core()
	before.UpTo = beforeConnectionMachine
	if err := Migrate(ctx, d, before); err != nil {
		t.Fatal(err)
	}
	onMachines, onPlatform, unset := "ws-"+uuid.NewString()[:8], "ws-"+uuid.NewString()[:8], "ws-"+uuid.NewString()[:8]
	for ws, execution := range map[string]string{onMachines: "dataplanes", onPlatform: "platform"} {
		if _, err := d.ExecContext(ctx, `INSERT INTO dataplane_settings (workspace_id, execution, updated_by, updated_at)
			VALUES ($1, $2, 'u1', now())`, ws, execution); err != nil {
			t.Fatal(err)
		}
	}
	docker, command, url := connection(t, d, onMachines, "docker"), connection(t, d, onMachines, "command"), connection(t, d, onMachines, "url")
	platformDocker, unsetDocker := connection(t, d, onPlatform, "docker"), connection(t, d, unset, "docker")
	if err := Migrate(ctx, d, Core()); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{docker: "machines", command: "machines", url: "platform", platformDocker: "platform", unsetDocker: "platform"} {
		var runOn string
		if err := d.QueryRowContext(ctx, `SELECT run_on FROM mcp_server_instances WHERE id = $1`, id).Scan(&runOn); err != nil || runOn != want {
			t.Errorf("%s runs on %q, %v; want %s", id, runOn, err, want)
		}
	}
	if _, err := d.ExecContext(ctx, `UPDATE mcp_server_instances SET run_on = 'machines' WHERE id = $1`, unsetDocker); err != nil {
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
	if _, err := p.DownTo(ctx, beforeConnectionMachine); err != nil {
		t.Fatal(err)
	}
	for ws, want := range map[string]string{onMachines: "dataplanes", onPlatform: "platform", unset: "dataplanes"} {
		var execution string
		if err := d.QueryRowContext(ctx, `SELECT execution FROM dataplane_settings WHERE workspace_id = $1`, ws).Scan(&execution); err != nil || execution != want {
			t.Errorf("%s runs on %q, %v; want %s", ws, execution, err, want)
		}
	}
}

func connection(t *testing.T, d *sql.DB, ws, transport string) string {
	t.Helper()
	id := uuid.NewString()
	if _, err := d.ExecContext(context.Background(), `WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by)
		VALUES ($1, 'mcp', 'mcp', $2, 'u1') RETURNING id)
		INSERT INTO mcp_server_instances (id, server_spec_id, json_spec, transport) SELECT id, 'spec', '{}', $3 FROM c`, id, ws, transport); err != nil {
		t.Fatal(err)
	}
	return id
}
