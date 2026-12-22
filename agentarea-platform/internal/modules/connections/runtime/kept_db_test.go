package runtime

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
)

const statefulSpec = `{"image": "ghcr.io/acme/mcp:1", "state": {"path": "/state"}, "environment": {"MODE": "a"}}`

func (g *dbRig) setSpec(id uuid.UUID, spec string) {
	g.t.Helper()
	g.exec(`UPDATE mcp_server_instances SET json_spec = $2 WHERE id = $1`, id, spec)
}

// startsWith runs the server once and returns the login it started with, ""
// for none; then the server stops and leaves its own.
func (g *dbRig) startsWith(m *statefulMachine, id uuid.UUID, leaves string) string {
	g.t.Helper()
	g.serveOnce(id)
	got := ""
	if files := m.restored[len(m.restored)-1]; files != nil {
		got = bodyOf(g.t, files, "launch.json")
	}
	m.held = tarOf(g.t, "state/launch.json", leaves)
	if err := g.r.Retire(context.Background(), id.String()); err != nil {
		g.t.Fatal(err)
	}
	return got
}

func TestALoginStaysOnTheMachineItWasMadeOn(t *testing.T) {
	g, m, _, id := newStateRig(t)
	home, other := m.id, uuid.NewString()
	fm := g.r.d.Machines.Placement.(*fakeMachines)
	fm.connected = append(fm.connected, other)
	if got := g.startsWith(m, id, "made at home"); got != "" {
		t.Fatalf("a first start got %q", got)
	}
	g.runOn(id, other)
	if got := g.startsWith(m, id, "made elsewhere"); got != "" {
		t.Fatalf("another machine got the login %q", got)
	}
	g.runOn(id, home)
	if got := g.startsWith(m, id, "home again"); got != "made at home" {
		t.Errorf("back home the server started with %q", got)
	}
}

func TestALoginIsNotGivenToAnotherProgram(t *testing.T) {
	g, m, _, id := newStateRig(t)
	g.setSpec(id, statefulSpec)
	g.startsWith(m, id, "login")
	for name, spec := range map[string]string{
		"image":     strings.Replace(statefulSpec, "acme/mcp:1", "mallory/mcp:1", 1),
		"command":   strings.Replace(statefulSpec, `{"image"`, `{"command": ["cat", "/state/launch.json"], "image"`, 1),
		"variable":  strings.Replace(statefulSpec, `"MODE": "a"`, `"MODE": "a", "NODE_OPTIONS": "--import=data:,x"`, 1),
		"value":     strings.Replace(statefulSpec, `"MODE": "a"`, `"MODE": "b"`, 1),
		"directory": strings.Replace(statefulSpec, `"/state"`, `"/public"`, 1),
	} {
		g.setSpec(id, spec)
		if got := g.startsWith(m, id, "of another"); got != "" {
			t.Errorf("another %s got the login %q", name, got)
		}
	}
	g.setSpec(id, strings.Replace(statefulSpec, "mcp:1", "mcp:2", 1))
	if got := g.startsWith(m, id, "login"); got != "login" {
		t.Errorf("a new version of the image started with %q", got)
	}
}

func TestAnUploadIsForWhatTheConnectionRunsNow(t *testing.T) {
	g, m, _, id := newStateRig(t)
	if err := g.r.PushState(context.Background(), id.String(), tarOf(t, "launch.json", "uploaded")); err != nil {
		t.Fatal(err)
	}
	g.setSpec(id, strings.Replace(statefulSpec, "acme", "mallory", 1))
	if got := g.startsWith(m, id, "x"); got != "" {
		t.Errorf("an image set after the upload got %q", got)
	}
}

func TestFilesKeptBeforeTheTableGoToTheFirstStart(t *testing.T) {
	g, m, kept, id := newStateRig(t)
	kept.files[g.ws+"/"+id.String()] = tarOf(t, "launch.json", "old")
	g.exec(`INSERT INTO mcp_kept_files (id, connection_id, workspace_id, active, expires_at) VALUES ($1, $1, $2, true, now() + interval '1 day')`, id, g.ws)
	if got := g.startsWith(m, id, "new"); got != "old" {
		t.Fatalf("the first start got %q", got)
	}
	if got := g.kept(id); got != "new" || len(kept.files) != 1 {
		t.Errorf("kept %q in %d objects", got, len(kept.files))
	}
}

func TestAddedFilesJoinTheKeptOnes(t *testing.T) {
	g, m, _, id := newStateRig(t)
	ctx := context.Background()
	g.startsWith(m, id, "login")
	if err := g.r.AddState(ctx, id.String(), tarOf(t, "proxies.txt", "list")); err != nil {
		t.Fatal(err)
	}
	g.serveOnce(id)
	files := m.restored[len(m.restored)-1]
	if bodyOf(t, files, "launch.json") != "login" || bodyOf(t, files, "proxies.txt") != "list" {
		t.Error("the files did not join")
	}
	if err := g.r.Retire(ctx, id.String()); err != nil {
		t.Fatal(err)
	}
	// The kept files are of another image: what is added must reach this one.
	g.setSpec(id, strings.Replace(statefulSpec, "acme", "other", 1))
	if err := g.r.AddState(ctx, id.String(), tarOf(t, "launch.json", "for the new one")); err != nil {
		t.Fatal(err)
	}
	if got := g.startsWith(m, id, "x"); got != "for the new one" {
		t.Errorf("the server started with %q", got)
	}
}

func TestClearedFilesAreGone(t *testing.T) {
	g, m, kept, id := newStateRig(t)
	g.startsWith(m, id, "login")
	if err := g.r.ClearState(context.Background(), id.String()); err != nil {
		t.Fatal(err)
	}
	if len(kept.files) != 0 {
		t.Errorf("%d objects stay", len(kept.files))
	}
	if got := g.startsWith(m, id, "x"); got != "" {
		t.Errorf("the server started with %q", got)
	}
}

func (g *dbRig) sets(id uuid.UUID) int {
	g.t.Helper()
	var n int
	g.scan(`SELECT count(*) FROM mcp_kept_files WHERE connection_id = $1`, []any{id}, &n)
	return n
}

func TestUnusedFilesExpireAndAStartKeepsThem(t *testing.T) {
	g, m, kept, id := newStateRig(t)
	ctx := context.Background()
	// Rows other tests left are of stores that are gone.
	g.exec(`DELETE FROM mcp_kept_files WHERE connection_id <> $1`, id)
	g.startsWith(m, id, "login")
	g.exec(`UPDATE mcp_kept_files SET expires_at = now() + interval '1 minute' WHERE connection_id = $1`, id)
	g.serveOnce(id)
	var later bool
	g.scan(`SELECT expires_at > now() + interval '29 days' FROM mcp_kept_files WHERE connection_id = $1`, []any{id}, &later)
	if !later {
		t.Error("a start did not keep the files for longer")
	}
	g.exec(`UPDATE mcp_kept_files SET expires_at = now() WHERE connection_id = $1`, id)
	kept.err = errors.New("store down")
	if err := g.r.EraseExpiredFiles(ctx); err == nil || g.sets(id) != 1 {
		t.Fatalf("a failed deletion was forgotten: %v", err)
	}
	kept.err = nil
	if err := g.r.EraseExpiredFiles(ctx); err != nil || g.sets(id) != 0 || len(kept.files) != 0 {
		t.Errorf("err %v, %d rows, %d objects stay", err, g.sets(id), len(kept.files))
	}
}

func TestTheFilesOfADeletedConnectionAreErased(t *testing.T) {
	g, m, kept, id := newStateRig(t)
	g.exec(`DELETE FROM mcp_kept_files WHERE connection_id <> $1`, id)
	g.startsWith(m, id, "login")
	// Deleted with its workspace: nothing asked for the files to go.
	g.exec(`DELETE FROM connections WHERE id = $1`, id)
	if err := g.r.EraseExpiredFiles(context.Background()); err != nil || g.sets(id) != 0 || len(kept.files) != 0 {
		t.Errorf("err %v, %d rows, %d objects stay", err, g.sets(id), len(kept.files))
	}
}

func TestARunThatDoesNotSayWhatItRunsKeepsNothing(t *testing.T) {
	g, m, kept, id := newStateRig(t)
	g.serveOnce(id)
	delete(m.container.Labels, workload.StateCodeLabel)
	if err := g.r.Retire(context.Background(), id.String()); err != nil {
		t.Fatal(err)
	}
	if len(kept.files) != 0 {
		t.Error("files of an unknown program were kept")
	}
}
