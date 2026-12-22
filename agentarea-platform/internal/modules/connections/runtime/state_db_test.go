package runtime

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/gateway"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

type memState struct {
	mu    sync.Mutex
	files map[string][]byte
	err   error
}

func (m *memState) Load(_ context.Context, ws, id string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.files[ws+"/"+id], m.err
}

func (m *memState) Save(_ context.Context, ws, id string, state []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err == nil {
		m.files[ws+"/"+id] = state
	}
	return m.err
}

func (m *memState) Delete(_ context.Context, ws, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.files, ws+"/"+id)
	return m.err
}

// statefulMachine is a machine whose agent keeps files: one container per
// instance, created, then started with its files, then removed.
type statefulMachine struct {
	*fakeMachine
	container  *workload.Status
	restored   [][]byte
	held       []byte
	restoreErr error
	saveErr    error
}

func (m *statefulMachine) Create(ctx context.Context, s workload.Spec) (workload.Status, error) {
	labels := map[string]string{workload.StateRevisionLabel: s.Labels[workload.StateRevisionLabel], workload.StateCodeLabel: s.Labels[workload.StateCodeLabel]}
	m.container = &workload.Status{Status: "running", Labels: labels}
	if s.StatePath != "" {
		m.container.Status, labels[workload.StatePathLabel] = "starting", s.StatePath
	}
	return m.fakeMachine.Create(ctx, s)
}

func (m *statefulMachine) Status(context.Context, string) (workload.Status, error) {
	if m.container == nil {
		return workload.Status{}, workload.ErrNotFound
	}
	return *m.container, nil
}

func (m *statefulMachine) Delete(ctx context.Context, id string) error {
	m.container = nil
	return m.fakeMachine.Delete(ctx, id)
}

func (m *statefulMachine) Restore(_ context.Context, _ string, state []byte) error {
	m.restored = append(m.restored, state)
	if m.restoreErr == nil {
		m.container.Status = "running"
	}
	return m.restoreErr
}

func (m *statefulMachine) Peek(context.Context, string) ([]byte, error) { return m.held, m.saveErr }

func (m *statefulMachine) Save(context.Context, string) ([]byte, error) { return m.held, m.saveErr }

func tarOf(t *testing.T, name, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	if err := w.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Size: int64(len(body)), Mode: 0o600}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, body); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func bodyOf(t *testing.T, archive []byte, name string) string {
	t.Helper()
	r := tar.NewReader(bytes.NewReader(archive))
	for {
		h, err := r.Next()
		if err != nil {
			t.Fatalf("%s is not in the archive: %v", name, err)
		}
		if h.Name == name {
			b, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
	}
}

func newStateRig(t *testing.T) (*dbRig, *statefulMachine, *memState, uuid.UUID) {
	t.Helper()
	box := uuid.NewString()
	kept := &memState{files: map[string][]byte{}}
	g, fm, _, _ := newMachineRig(t, box)
	g.r.d.State = kept
	m := &statefulMachine{fakeMachine: &fakeMachine{id: box}, held: tarOf(t, "state/launch.json", "from the run")}
	g.r.d.Machines = &Machines{Placement: fm, Backend: func(string) (MachineBackend, error) { return m, nil }}
	id := g.instanceOn(box)
	g.exec(`UPDATE mcp_server_instances SET json_spec = '{"image": "ghcr.io/acme/mcp:1", "state": {"path": "/state"}}' WHERE id = $1`, id)
	return g, m, kept, id
}

func (g *dbRig) serveOnce(id uuid.UUID) {
	g.t.Helper()
	a, err := g.admit(id)
	if err != nil {
		g.t.Fatal(err)
	}
	if err := a.Lease.Finish(context.Background()); err != nil {
		g.t.Fatal(err)
	}
}

func TestPushedFilesReachTheServerAndItsOwnComeBack(t *testing.T) {
	g, m, _, id := newStateRig(t)
	ctx := context.Background()
	if err := g.r.PushState(ctx, id.String(), tarOf(t, "launch.json", "pushed")); err != nil {
		t.Fatal(err)
	}
	g.serveOnce(id)
	if len(m.restored) != 1 || bodyOf(t, m.restored[0], "launch.json") != "pushed" {
		t.Fatalf("restored %d archives", len(m.restored))
	}
	if m.specs[0].StatePath != "/state" {
		t.Errorf("state path = %q", m.specs[0].StatePath)
	}
	if err := g.r.Retire(ctx, id.String()); err != nil {
		t.Fatal(err)
	}
	got, err := g.latestFiles(id)
	if err != nil {
		t.Fatal(err)
	}
	if bodyOf(t, got, "launch.json") != "from the run" {
		t.Error("the run's files were not kept")
	}
}

func TestFilesPushedOverARunningServerAreNotReplacedByItsOwn(t *testing.T) {
	g, m, _, id := newStateRig(t)
	ctx := context.Background()
	g.serveOnce(id)
	if err := g.r.PushState(ctx, id.String(), tarOf(t, "launch.json", "pushed")); err != nil {
		t.Fatal(err)
	}
	if len(m.removed) != 1 {
		t.Errorf("the running server was removed %d times, want 1", len(m.removed))
	}
	got, err := g.latestFiles(id)
	if err != nil {
		t.Fatal(err)
	}
	if bodyOf(t, got, "launch.json") != "pushed" {
		t.Error("the stopped server's files replaced the pushed ones")
	}
}

func TestFilesAreNotReplacedDuringACall(t *testing.T) {
	g, _, kept, id := newStateRig(t)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	if err := g.r.PushState(context.Background(), id.String(), tarOf(t, "a", "b")); !errors.Is(err, gateway.ErrInstanceBusy) {
		t.Errorf("err = %v, want ErrInstanceBusy", err)
	}
	var refused *service.RuntimeRetirementError
	if err := g.r.PushState(context.Background(), id.String(), tarOf(t, "a", "b")); !errors.As(err, &refused) || !refused.Conflict {
		t.Errorf("err = %v, want a conflict", err)
	}
	if len(kept.files) != 0 {
		t.Error("files were kept during a call")
	}
}

func TestAServerWhoseFilesCannotBeSavedIsNotRemoved(t *testing.T) {
	g, m, _, id := newStateRig(t)
	g.serveOnce(id)
	m.saveErr = errors.New("disk failed")
	if err := g.r.Retire(context.Background(), id.String()); err == nil {
		t.Fatal("retired a server whose files were lost")
	}
	if len(m.removed) != 0 {
		t.Error("the server was removed with its files")
	}
	if _, err := g.admit(id); err == nil || len(m.removed) != 0 {
		t.Errorf("the next call replaced the server without its files: %v, removed %d", err, len(m.removed))
	}
	m.saveErr = nil
	g.serveOnce(id)
	if bodyOf(t, m.restored[len(m.restored)-1], "launch.json") != "from the run" {
		t.Error("the next run did not start with the files of the last")
	}
}

// latestFiles is the connection's only set of kept files.
func (g *dbRig) latestFiles(id uuid.UUID) ([]byte, error) {
	g.t.Helper()
	var rows []store.KeptFilesOfRow
	if err := g.r.readQ(context.Background(), func(s *store.Queries) error {
		var err error
		rows, err = s.KeptFilesOf(context.Background(), id)
		return err
	}); err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		g.t.Fatalf("%d sets of files are kept, want 1", len(rows))
	}
	return g.r.d.State.Load(context.Background(), g.ws, rows[0].ID.String())
}

func (g *dbRig) kept(id uuid.UUID) string {
	g.t.Helper()
	got, err := g.latestFiles(id)
	if err != nil {
		g.t.Fatal(err)
	}
	return bodyOf(g.t, got, "launch.json")
}

func TestAContainerThatNeverStartedDoesNotReplaceTheFiles(t *testing.T) {
	g, m, _, id := newStateRig(t)
	ctx := context.Background()
	if err := g.r.PushState(ctx, id.String(), tarOf(t, "launch.json", "pushed")); err != nil {
		t.Fatal(err)
	}
	g.serveOnce(id)
	// The process died between creating the next container and starting it.
	m.container = &workload.Status{Status: "starting", Labels: map[string]string{
		workload.StatePathLabel: "/state", workload.StateRevisionLabel: uuid.NewString()}}
	m.held = tarOf(t, "state/launch.json", "half copied")
	if err := g.r.Retire(ctx, id.String()); err != nil {
		t.Fatal(err)
	}
	if got := g.kept(id); got != "pushed" {
		t.Errorf("kept %q", got)
	}
}

func TestFilesPushedAfterAFailedStopStay(t *testing.T) {
	g, m, _, id := newStateRig(t)
	ctx := context.Background()
	g.serveOnce(id)
	m.saveErr = errors.New("disk failed")
	if err := g.r.Retire(ctx, id.String()); err == nil {
		t.Fatal("retired a server whose files were lost")
	}
	m.saveErr = nil
	if err := g.r.PushState(ctx, id.String(), tarOf(t, "launch.json", "pushed")); err != nil {
		t.Fatal(err)
	}
	g.serveOnce(id)
	if got := bodyOf(t, m.restored[len(m.restored)-1], "launch.json"); got != "pushed" {
		t.Errorf("the next run started with %q", got)
	}
}

func TestAnOldContainerIsReplacedNotAdopted(t *testing.T) {
	g, m, _, id := newStateRig(t)
	g.serveOnce(id)
	old := *m.container
	if err := g.r.PushState(context.Background(), id.String(), tarOf(t, "launch.json", "pushed")); err != nil {
		t.Fatal(err)
	}
	m.container = &old
	g.serveOnce(id)
	if m.creates != 2 || bodyOf(t, m.restored[1], "launch.json") != "pushed" {
		t.Errorf("the old container served: %d creates", m.creates)
	}
}

func TestAMachineThatWasAwayGivesItsFilesBack(t *testing.T) {
	g, m, _, id := newStateRig(t)
	ctx := context.Background()
	g.serveOnce(id)
	fm := g.r.d.Machines.Placement.(*fakeMachines)
	fm.connected = nil
	if err := g.r.Lost(ctx, m.id); err != nil {
		t.Fatal(err)
	}
	if g.boundMachine(id) != "" {
		t.Fatal("the lost machine still holds the workload")
	}
	fm.connected = []string{m.id}
	m.running = []string{id.String()}
	if err := g.r.Connected(ctx, g.ws, m.id); err != nil {
		t.Fatal(err)
	}
	if got := g.kept(id); got != "from the run" {
		t.Errorf("kept %q", got)
	}
}

func TestFilesTooLargeToKeepDoNotHoldTheServer(t *testing.T) {
	g, m, _, id := newStateRig(t)
	g.serveOnce(id)
	m.saveErr = &workload.StateError{Reason: "larger than 40 MiB"}
	if err := g.r.Retire(context.Background(), id.String()); err != nil || len(m.removed) != 1 {
		t.Errorf("err = %v, removed %d", err, len(m.removed))
	}
}

func TestAServerThatCannotGetItsFilesDoesNotRun(t *testing.T) {
	g, m, _, id := newStateRig(t)
	m.restoreErr = workload.ErrStateUnsupported
	if _, err := g.admit(id); err == nil {
		t.Fatal("the server runs without its files")
	}
	if len(m.removed) != 1 {
		t.Errorf("the half-started server was removed %d times, want 1", len(m.removed))
	}
}

func TestAConnectionThatDeclaresNoStateKeepsNoFiles(t *testing.T) {
	g, m, _, id := newStateRig(t)
	g.exec(`UPDATE mcp_server_instances SET json_spec = '{"image": "ghcr.io/acme/mcp:1"}' WHERE id = $1`, id)
	g.serveOnce(id)
	if len(m.restored) != 0 || m.specs[0].StatePath != "" {
		t.Error("a server without state was given files")
	}
	if err := g.r.PushState(context.Background(), id.String(), tarOf(t, "a", "b")); !errors.Is(err, ErrNoState) {
		t.Errorf("err = %v, want ErrNoState", err)
	}
}
