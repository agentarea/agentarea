package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// fakeChoices is dataplanes' answer to which machines the caller may name.
type fakeChoices struct {
	allowed map[string]bool
	down    error
	asked   []string
	names   map[string]string
}

func (f *fakeChoices) Choose(_ context.Context, _ authn.Caller, id string) error {
	f.asked = append(f.asked, id)
	if f.down != nil {
		return f.down
	}
	if !f.allowed[id] {
		return fmt.Errorf("%w: %s", dataplanesapi.ErrNotChoosable, id)
	}
	return nil
}

func (f *fakeChoices) Named(_ context.Context, _ scope.Workspace, name string) ([]string, error) {
	var out []string
	for id, n := range f.names {
		if n == name {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (f *fakeChoices) Name(_ context.Context, _ scope.Workspace, id string) (string, bool, error) {
	n, ok := f.names[id]
	return n, ok, nil
}

// machines gives the fixture's workspace a machine the caller may name, and
// one it may not.
func machines(t *testing.T, f *instFixture) (*fakeChoices, string, string) {
	t.Helper()
	mine, theirs := uuid.NewString(), uuid.NewString()
	for _, id := range []string{mine, theirs} {
		globalExec(t, f.pools, `INSERT INTO dataplanes (id, workspace_id, name, key_hash, key_prefix, created_at)
			VALUES ($1::uuid, $2, 'box', $1::text, 'aadpk_', now())`, id, f.c.Workspace.ID())
	}
	ch := &fakeChoices{allowed: map[string]bool{mine: true}, names: map[string]string{mine: "box", theirs: "other"}}
	f.svc.d.Machines = ch
	return ch, mine, theirs
}

func (f *instFixture) storedMachine(t *testing.T, id string) *string {
	t.Helper()
	var m *string
	if err := f.pool.QueryRow(context.Background(), `SELECT dataplane_id::text FROM mcp_server_instances WHERE id = $1`, id).Scan(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAConnectionNamesAMachineTheCallerMayUse(t *testing.T) {
	f := newInstFixture(t)
	ch, mine, _ := machines(t, f)
	v, err := f.svc.CreateInstance(context.Background(), f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil), DataplaneID: &mine})
	if err != nil {
		t.Fatal(err)
	}
	if v.Instance.DataplaneID == nil || *v.Instance.DataplaneID != mine || !slices.Equal(ch.asked, []string{mine}) {
		t.Fatalf("view %v, asked %v", v.Instance.DataplaneID, ch.asked)
	}
	if m := f.storedMachine(t, v.Instance.ID); m == nil || *m != mine {
		t.Fatalf("stored %v", m)
	}
}

func TestAConnectionCannotNameAMachineTheCallerMayNotUse(t *testing.T) {
	f := newInstFixture(t)
	_, _, theirs := machines(t, f)
	_, err := f.svc.CreateInstance(context.Background(), f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil), DataplaneID: &theirs})
	if got := refusal(t, err); got != "Machine "+theirs+" was not found in this workspace" {
		t.Fatalf("refusal %q", got)
	}
	if n := f.outbox(t, EventInstanceCreated); n != 0 {
		t.Fatalf("created anyway: %d events", n)
	}
}

func TestAnUndecidedMachineCheckRefusesTheWrite(t *testing.T) {
	f := newInstFixture(t)
	ch, mine, _ := machines(t, f)
	down := errors.New("graph unreachable")
	ch.down = down
	_, err := f.svc.CreateInstance(context.Background(), f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil), DataplaneID: &mine})
	if !errors.Is(err, down) {
		t.Fatalf("err %v", err)
	}
}

func TestOnlyAContainerServerRunsOnAMachine(t *testing.T) {
	f := newInstFixture(t)
	ch, mine, _ := machines(t, f)
	remote := "https://mcp.example.com/mcp"
	_, err := f.svc.CreateInstance(context.Background(), f.c, InstanceCreate{Name: "remote", DataplaneID: &mine,
		JSONSpec: map[string]any{"type": "url", "endpoint_url": remote}})
	if got := refusal(t, err); got != "dataplane_id applies to docker and command servers only" {
		t.Fatalf("refusal %q", got)
	}
	if len(ch.asked) != 0 {
		t.Fatalf("asked %v", ch.asked)
	}
}

func TestWithoutDataPlanesNoConnectionNamesAMachine(t *testing.T) {
	f := newInstFixture(t)
	m := uuid.NewString()
	_, err := f.svc.CreateInstance(context.Background(), f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil), DataplaneID: &m})
	if got := refusal(t, err); got != "machines are not enabled on this deployment" {
		t.Fatalf("refusal %q", got)
	}
}

// A change of machine stops the running workload so the next start places
// it anew; a patch that keeps the machine neither asks nor stops it.
func TestChangingTheMachineStopsTheWorkloadAndKeepingItDoesNot(t *testing.T) {
	f := newInstFixture(t)
	ch, mine, theirs := machines(t, f)
	ctx := context.Background()
	v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil)})
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse(v.Instance.ID)
	if _, err := f.svc.UpdateInstance(ctx, f.c, id, InstancePatchIn{DataplaneID: &mine, DataplaneIDSet: true}); err != nil {
		t.Fatal(err)
	}
	if m := f.storedMachine(t, v.Instance.ID); m == nil || *m != mine || len(f.runtime.retired) != 1 {
		t.Fatalf("stored %v, retired %v", m, f.runtime.retired)
	}
	name := "renamed"
	if _, err := f.svc.UpdateInstance(ctx, f.c, id, InstancePatchIn{Name: &name, DataplaneID: &mine, DataplaneIDSet: true}); err != nil {
		t.Fatal(err)
	}
	if len(f.runtime.retired) != 1 || len(ch.asked) != 1 {
		t.Fatalf("keeping the machine: retired %v, asked %v", f.runtime.retired, ch.asked)
	}
	if _, err := f.svc.UpdateInstance(ctx, f.c, id, InstancePatchIn{Name: &name}); err != nil {
		t.Fatal(err)
	}
	if m := f.storedMachine(t, v.Instance.ID); m == nil || *m != mine {
		t.Fatalf("a patch without dataplane_id changed it: %v", m)
	}
	_, err = f.svc.UpdateInstance(ctx, f.c, id, InstancePatchIn{DataplaneID: &theirs, DataplaneIDSet: true})
	if got := refusal(t, err); got != "Machine "+theirs+" was not found in this workspace" {
		t.Fatalf("refusal %q", got)
	}
	if m := f.storedMachine(t, v.Instance.ID); m == nil || *m != mine || len(f.runtime.retired) != 1 {
		t.Fatalf("a refused machine: stored %v, retired %v", m, f.runtime.retired)
	}
	if _, err := f.svc.UpdateInstance(ctx, f.c, id, InstancePatchIn{DataplaneIDSet: true}); err != nil {
		t.Fatal(err)
	}
	if m := f.storedMachine(t, v.Instance.ID); m != nil || len(f.runtime.retired) != 2 || len(ch.asked) != 2 {
		t.Fatalf("back to the platform: stored %v, retired %v, asked %v", m, f.runtime.retired, ch.asked)
	}
}

func TestACallerWhoMayNotEditTheConnectionCannotSetItsMachine(t *testing.T) {
	f := newInstFixture(t)
	ch, mine, _ := machines(t, f)
	ctx := context.Background()
	v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil)})
	if err != nil {
		t.Fatal(err)
	}
	f.graph.denied = map[string]bool{v.Instance.ID: true}
	if _, err := f.svc.UpdateItem(ctx, f.c, uuid.MustParse(v.Instance.ID), InstancePatchIn{DataplaneID: &mine, DataplaneIDSet: true}, ConnectionPatch{}); err == nil {
		t.Fatal("set the machine without edit")
	}
	if m := f.storedMachine(t, v.Instance.ID); m != nil || len(ch.asked) != 0 {
		t.Fatalf("stored %v, asked %v", m, ch.asked)
	}
}

func TestAnExportNamesTheConnectionsMachine(t *testing.T) {
	f := newInstFixture(t)
	_, mine, _ := machines(t, f)
	ctx := context.Background()
	if _, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil), DataplaneID: &mine}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "plain", ServerSpecID: imageSpec(t, f, nil)}); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.ExportInstances(ctx, f.c)
	if err != nil {
		t.Fatal(err)
	}
	machineOf := map[string]string{}
	for _, e := range got {
		machineOf[e.Name] = e.Machine
	}
	if machineOf["browser"] != "box" || machineOf["plain"] != "" {
		t.Fatalf("%v", machineOf)
	}
}
