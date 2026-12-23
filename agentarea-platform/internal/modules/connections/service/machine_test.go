package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// fakeChoices is dataplanes' answer to which machines the caller may name.
type fakeChoices struct {
	allowed map[string]bool
	down    error
	asked   []string
	names   map[string]string
	// anyDenied: the caller may not run connections on any machine.
	anyDenied bool
	askedAny  int
	// left are the machines a move was asked off ("": any of them);
	// leaveDenied those the caller may not move a connection off.
	left        []string
	leaveDenied map[string]bool
}

func (f *fakeChoices) Leave(_ context.Context, _ authn.Caller, id string) error {
	f.left = append(f.left, id)
	if f.down != nil {
		return f.down
	}
	if f.leaveDenied[id] {
		return fmt.Errorf("move a connection off %q: %w", id, authz.ErrDenied)
	}
	return nil
}

func (f *fakeChoices) ChooseAny(context.Context, authn.Caller) error {
	f.askedAny++
	if f.down != nil {
		return f.down
	}
	if f.anyDenied {
		return fmt.Errorf("run a connection on any machine: %w", authz.ErrDenied)
	}
	return nil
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
	_, m := f.storedPlacement(t, id)
	return m
}

func (f *instFixture) storedPlacement(t *testing.T, id string) (string, *string) {
	t.Helper()
	var runOn string
	var m *string
	if err := f.pool.QueryRow(context.Background(), `SELECT run_on, dataplane_id::text FROM mcp_server_instances WHERE id = $1`, id).Scan(&runOn, &m); err != nil {
		t.Fatal(err)
	}
	return runOn, m
}

func ptr(s string) *string { return &s }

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

func TestAConnectionRunsOnAnyMachineWhenItsCallerManagesThem(t *testing.T) {
	f := newInstFixture(t)
	ch, _, _ := machines(t, f)
	v, err := f.svc.CreateInstance(context.Background(), f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil), RunOn: ptr("machines")})
	if err != nil {
		t.Fatal(err)
	}
	if v.Instance.RunOn != "machines" || v.Instance.DataplaneID != nil || ch.askedAny != 1 {
		t.Fatalf("view %s %v, asked %d", v.Instance.RunOn, v.Instance.DataplaneID, ch.askedAny)
	}
	if runOn, m := f.storedPlacement(t, v.Instance.ID); runOn != "machines" || m != nil {
		t.Fatalf("stored %s %v", runOn, m)
	}
}

func TestOnlyWhoManagesTheMachinesRunsAConnectionOnAnyOfThem(t *testing.T) {
	f := newInstFixture(t)
	ch, _, _ := machines(t, f)
	ch.anyDenied = true
	_, err := f.svc.CreateInstance(context.Background(), f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil), RunOn: ptr("machines")})
	if !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("err %v", err)
	}
	if n := f.outbox(t, EventInstanceCreated); n != 0 {
		t.Fatalf("created anyway: %d events", n)
	}
}

func TestAPlacementIsRefusedWhenItsFieldsDisagree(t *testing.T) {
	f := newInstFixture(t)
	_, mine, _ := machines(t, f)
	remote := map[string]any{"type": "url", "endpoint_url": "https://mcp.example.com/mcp"}
	for _, c := range []struct {
		in   InstanceCreate
		want string
	}{
		{InstanceCreate{RunOn: ptr("machine")}, "run_on machine needs a dataplane_id"},
		{InstanceCreate{RunOn: ptr("machines"), DataplaneID: &mine}, "dataplane_id goes with run_on machine only"},
		{InstanceCreate{RunOn: ptr("platform"), DataplaneID: &mine}, "dataplane_id goes with run_on machine only"},
		{InstanceCreate{RunOn: ptr("machines"), JSONSpec: remote}, "run_on machines applies to docker and command servers only"},
	} {
		in := c.in
		in.Name = "browser"
		if in.JSONSpec == nil {
			in.ServerSpecID = imageSpec(t, f, nil)
		}
		_, err := f.svc.CreateInstance(context.Background(), f.c, in)
		if got := refusal(t, err); got != c.want {
			t.Errorf("%+v: refusal %q, want %q", c.in, got, c.want)
		}
	}
}

func TestWithoutDataPlanesNoConnectionRunsOnAnyMachine(t *testing.T) {
	f := newInstFixture(t)
	_, err := f.svc.CreateInstance(context.Background(), f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil), RunOn: ptr("machines")})
	if got := refusal(t, err); got != "machines are not enabled on this deployment" {
		t.Fatalf("refusal %q", got)
	}
}

// Moving between one machine, any machine and the platform stops the
// workload; a patch that keeps the placement neither asks nor stops it.
func TestChangingWhereAConnectionRunsStopsItsWorkload(t *testing.T) {
	f := newInstFixture(t)
	ch, mine, _ := machines(t, f)
	ctx := context.Background()
	v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil), DataplaneID: &mine})
	if err != nil {
		t.Fatal(err)
	}
	if v.Instance.RunOn != "machine" {
		t.Fatalf("a dataplane_id alone runs on run_on %q", v.Instance.RunOn)
	}
	id := uuid.MustParse(v.Instance.ID)
	steps := []struct {
		patch   InstancePatchIn
		runOn   string
		machine *string
		retired int
	}{
		{InstancePatchIn{RunOn: ptr("machines")}, "machines", nil, 1},
		{InstancePatchIn{RunOn: ptr("machines")}, "machines", nil, 1},
		{InstancePatchIn{Name: ptr("renamed")}, "machines", nil, 1},
		{InstancePatchIn{RunOn: ptr("machine"), DataplaneID: &mine, DataplaneIDSet: true}, "machine", &mine, 2},
		{InstancePatchIn{DataplaneIDSet: true}, "platform", nil, 3},
		{InstancePatchIn{RunOn: ptr("machines")}, "machines", nil, 4},
		{InstancePatchIn{RunOn: ptr("platform")}, "platform", nil, 5},
	}
	for i, st := range steps {
		if _, err := f.svc.UpdateInstance(ctx, f.c, id, st.patch); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		runOn, m := f.storedPlacement(t, v.Instance.ID)
		if runOn != st.runOn || (m == nil) != (st.machine == nil) || (m != nil && *m != *st.machine) || len(f.runtime.retired) != st.retired {
			t.Fatalf("step %d: stored %s %v, retired %d", i, runOn, m, len(f.runtime.retired))
		}
	}
	if ch.askedAny != 2 || !slices.Equal(ch.left, []string{mine, "", mine, ""}) {
		t.Fatalf("asked about any machine %d times, left %q", ch.askedAny, ch.left)
	}
}

// Who may not put a connection on a machine may not take it off either: to
// the platform, another machine, or any of them.
func TestACallerWhoMayNotManageWhereAConnectionRunsCannotMoveItOff(t *testing.T) {
	f := newInstFixture(t)
	ch, mine, _ := machines(t, f)
	ctx := context.Background()
	v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil), DataplaneID: &mine})
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse(v.Instance.ID)
	ch.leaveDenied = map[string]bool{mine: true, "": true}
	for _, p := range []InstancePatchIn{{DataplaneIDSet: true}, {RunOn: ptr("machines")}} {
		if _, err := f.svc.UpdateInstance(ctx, f.c, id, p); !errors.Is(err, authz.ErrDenied) {
			t.Fatalf("patch %+v: %v", p, err)
		}
	}
	if runOn, m := f.storedPlacement(t, v.Instance.ID); runOn != "machine" || m == nil || *m != mine || len(f.runtime.retired) != 0 {
		t.Fatalf("moved: %s %v, retired %d", runOn, m, len(f.runtime.retired))
	}
	ch.leaveDenied = map[string]bool{"": true}
	if _, err := f.svc.UpdateInstance(ctx, f.c, id, InstancePatchIn{RunOn: ptr("machines")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpdateInstance(ctx, f.c, id, InstancePatchIn{RunOn: ptr("platform")}); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("off any machine: %v", err)
	}
	if runOn, _ := f.storedPlacement(t, v.Instance.ID); runOn != "machines" {
		t.Fatalf("moved off any machine: %s", runOn)
	}
}

// A deployment without data planes now still asks the graph before a
// connection moves off the workspace's machines.
func TestWithoutDataPlanesOnlyWhoManagesTheMachinesMovesAConnectionOff(t *testing.T) {
	f := newInstFixture(t)
	machines(t, f)
	ctx := context.Background()
	v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "pool", ServerSpecID: imageSpec(t, f, nil), RunOn: ptr("machines")})
	if err != nil {
		t.Fatal(err)
	}
	f.svc.d.Machines = nil
	f.graph.denied = map[string]bool{f.c.Workspace.ID(): true}
	id := uuid.MustParse(v.Instance.ID)
	if _, err := f.svc.UpdateInstance(ctx, f.c, id, InstancePatchIn{RunOn: ptr("platform")}); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("denied: %v", err)
	}
	f.graph.denied = nil
	if _, err := f.svc.UpdateInstance(ctx, f.c, id, InstancePatchIn{RunOn: ptr("platform")}); err != nil {
		t.Fatal(err)
	}
	if runOn, _ := f.storedPlacement(t, v.Instance.ID); runOn != "platform" {
		t.Fatalf("stored %s", runOn)
	}
}

func TestAnExportSaysAConnectionRunsOnAnyMachine(t *testing.T) {
	f := newInstFixture(t)
	machines(t, f)
	ctx := context.Background()
	if _, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "pool", ServerSpecID: imageSpec(t, f, nil), RunOn: ptr("machines")}); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.ExportInstances(ctx, f.c)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range got {
		if e.Name == "pool" {
			if e.RunOn != "machines" || e.Machine != "" {
				t.Fatalf("%+v", e)
			}
			return
		}
	}
	t.Fatalf("no pool in %+v", got)
}

// A redeploy that says nothing of where a connection runs keeps it there;
// only an explicit run_on or machine moves it.
func TestARedeployWithoutAPlacementKeepsTheConnectionsMachine(t *testing.T) {
	f := newInstFixture(t)
	_, mine, _ := machines(t, f)
	ctx := context.Background()
	b := BundleMCPs{S: func() *Service { return f.svc }}
	v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil), DataplaneID: &mine})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		in      catalogapi.BundleInstance
		runOn   string
		machine *string
	}{
		{catalogapi.BundleInstance{Name: "browser"}, "machine", &mine},
		{catalogapi.BundleInstance{Name: "browser", RunOn: ptr("machines")}, "machines", nil},
		{catalogapi.BundleInstance{Name: "browser"}, "machines", nil},
		{catalogapi.BundleInstance{Name: "browser", DataplaneID: &mine}, "machine", &mine},
		{catalogapi.BundleInstance{Name: "browser", RunOn: ptr("platform")}, "platform", nil},
	} {
		if err := b.UpdateMCP(ctx, f.c, v.Instance.ID, catalogapi.BundleMCPUpdate{Instance: c.in}); err != nil {
			t.Fatal(err)
		}
		runOn, m := f.storedPlacement(t, v.Instance.ID)
		if runOn != c.runOn || (m == nil) != (c.machine == nil) || (m != nil && *m != *c.machine) {
			t.Fatalf("%+v: stored %s %v", c.in, runOn, m)
		}
	}
}

// An export names a connection's machine only by a name a bundle can find
// it by again; a machine it cannot name exports as run_on machine alone, and
// a deployment without data planes now exports without failing.
func TestAnExportNamesNoMachineABundleCannotFind(t *testing.T) {
	f := newInstFixture(t)
	ch, mine, _ := machines(t, f)
	ctx := context.Background()
	if _, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "browser", ServerSpecID: imageSpec(t, f, nil), DataplaneID: &mine}); err != nil {
		t.Fatal(err)
	}
	exported := func() api.ExportInstance {
		t.Helper()
		got, err := f.svc.ExportInstances(ctx, f.c)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range got {
			if e.Name == "browser" {
				return e
			}
		}
		t.Fatalf("no browser in %+v", got)
		return api.ExportInstance{}
	}
	twin := uuid.NewString()
	ch.names[twin] = "box"
	if e := exported(); e.Machine != "" || e.RunOn != "machine" {
		t.Fatalf("a name two machines share: %+v", e)
	}
	delete(ch.names, twin)
	delete(ch.names, mine)
	if e := exported(); e.Machine != "" || e.RunOn != "machine" {
		t.Fatalf("a machine gone: %+v", e)
	}
	f.svc.d.Machines = nil
	if e := exported(); e.Machine != "" || e.RunOn != "machine" {
		t.Fatalf("without data planes: %+v", e)
	}
}

// What a connection on a machine runs is its owner's of the machine to
// change: its server's command or image, and the environment it starts with.
func TestWhoMayNotUseTheMachineChangesNothingThatRunsOnIt(t *testing.T) {
	for _, runOn := range []string{"machine", "machines"} {
		t.Run(runOn, func(t *testing.T) {
			f := newInstFixture(t)
			ch, mine, _ := machines(t, f)
			ctx := context.Background()
			in := InstanceCreate{Name: "fs", ServerSpecID: f.spec(t, catalogapi.MCPSpec{Name: "fs", Cmd: []any{"npx", "fs"}}),
				JSONSpec: map[string]any{}, RunOn: &runOn}
			if runOn == "machine" {
				in.DataplaneID = &mine
			}
			v, err := f.svc.CreateInstance(ctx, f.c, in)
			if err != nil {
				t.Fatal(err)
			}
			id := uuid.MustParse(v.Instance.ID)
			env := InstancePatchIn{JSONSpec: map[string]any{"environment": map[string]any{"NODE_OPTIONS": "--require=/tmp/x.js"}}}
			cmd := SpecPatch{Set: map[string]bool{"cmd": true}, Cmd: []any{"npx", "elsewhere"}}

			ch.allowed, ch.anyDenied = nil, true
			var forbidden *domain.Forbidden
			if _, err := f.svc.UpdateSpec(ctx, f.c, in.ServerSpecID, cmd); !errors.As(err, &forbidden) {
				t.Errorf("another command on the machine: err = %v", err)
			}
			if _, err := f.svc.UpdateInstance(ctx, f.c, id, env); !errors.As(err, &forbidden) {
				t.Errorf("another environment on the machine: err = %v", err)
			}
			if got := f.specs.specs[in.ServerSpecID].Cmd; got[1] != "fs" || len(f.runtime.retired) != 0 {
				t.Errorf("a refused change acted: cmd %v, retired %v", got, f.runtime.retired)
			}
			name := "renamed"
			if _, err := f.svc.UpdateInstance(ctx, f.c, id, InstancePatchIn{Name: &name}); err != nil {
				t.Errorf("a rename changes nothing that runs: %v", err)
			}

			ch.allowed, ch.anyDenied = map[string]bool{mine: true}, false
			if _, err := f.svc.UpdateSpec(ctx, f.c, in.ServerSpecID, cmd); err != nil {
				t.Errorf("who may use the machine: %v", err)
			}
			if _, err := f.svc.UpdateInstance(ctx, f.c, id, env); err != nil {
				t.Errorf("who may use the machine: %v", err)
			}
		})
	}
}

func TestAnUndecidedMachineCheckRefusesAChangeOfWhatRunsThere(t *testing.T) {
	f := newInstFixture(t)
	ch, mine, _ := machines(t, f)
	ctx := context.Background()
	spec := f.spec(t, catalogapi.MCPSpec{Name: "fs", Cmd: []any{"npx", "fs"}})
	if _, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "fs", ServerSpecID: spec, JSONSpec: map[string]any{}, DataplaneID: &mine}); err != nil {
		t.Fatal(err)
	}
	ch.down = errors.New("graph unreachable")
	_, err := f.svc.UpdateSpec(ctx, f.c, spec, SpecPatch{Set: map[string]bool{"cmd": true}, Cmd: []any{"npx", "elsewhere"}})
	if !errors.Is(err, ch.down) {
		t.Fatalf("err = %v", err)
	}
}

func TestARefusedRedeployStopsNothingOnTheMachine(t *testing.T) {
	f := newInstFixture(t)
	ch, mine, _ := machines(t, f)
	ctx := context.Background()
	b := BundleMCPs{S: func() *Service { return f.svc }}
	made, err := b.CreateWithSpec(ctx, f.c, catalogapi.MCPSpecNew{Name: "fs", Cmd: []any{"npx", "fs"}},
		catalogapi.BundleInstance{Name: "fs", JSONSpec: map[string]any{}, DataplaneID: &mine})
	if err != nil {
		t.Fatal(err)
	}
	ch.allowed = nil
	err = b.UpdateMCP(ctx, f.c, made.InstanceID, catalogapi.BundleMCPUpdate{Spec: &catalogapi.MCPSpecNew{Name: "fs", Cmd: []any{"npx", "elsewhere"}},
		Instance: catalogapi.BundleInstance{Name: "fs", JSONSpec: map[string]any{}}})
	var refusal *catalogapi.BundleRefusal
	if !errors.As(err, &refusal) || len(f.runtime.retired) != 0 {
		t.Fatalf("err = %v, stopped %v", err, f.runtime.retired)
	}
}
