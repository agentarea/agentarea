package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

const gib = int64(1) << 30

// machine joins a connected machine of ws1 reporting free bytes, with a
// default workload limit of 512 MiB.
func (f *fixture) machine(t *testing.T, name string, free int64) string {
	t.Helper()
	id := f.join(t, name).ID
	f.report(id, &api.Capacity{MemoryTotalBytes: 16 * gib, MemoryAvailableBytes: free, DefaultMemoryBytes: gib / 2, CPUs: 4})
	f.links.up[id] = true
	return id
}

func (f *fixture) report(id string, c *api.Capacity) {
	at := f.now
	for i := range f.store.planes {
		if f.store.planes[i].d.ID == id {
			f.store.planes[i].d.Capacity = c
			f.store.planes[i].d.CapacityAt = &at
		}
	}
}

func (f *fixture) free(t *testing.T, id string) int64 {
	t.Helper()
	for _, r := range f.store.planes {
		if r.d.ID == id {
			return r.d.Capacity.MemoryAvailableBytes
		}
	}
	t.Fatalf("no machine %s", id)
	return 0
}

func noMachine(t *testing.T, err error, want string) {
	t.Helper()
	if !errors.Is(err, api.ErrNoMachine) || !strings.Contains(err.Error(), want) {
		t.Fatalf("err %v, want ErrNoMachine saying %q", err, want)
	}
}

func ids(cands []api.Candidate) []string {
	var out []string
	for _, c := range cands {
		out = append(out, c.ID)
	}
	return out
}

func TestCandidatesAreTheConnectedMachinesWithTheirReports(t *testing.T) {
	f := newFixture()
	a := f.machine(t, "a", 2*gib)
	b := f.machine(t, "b", 6*gib)
	got, err := f.svc.Candidates(context.Background(), ws1)
	if err != nil || !slices.Equal(ids(got), []string{a, b}) {
		t.Fatalf("candidates %v, %v; want %s and %s", ids(got), err, a, b)
	}
	if got[1].Name != "b" || got[1].Capacity.MemoryAvailableBytes != 6*gib || got[1].Capacity.DefaultMemoryBytes != gib/2 {
		t.Fatalf("candidate %+v", got[1])
	}
}

func TestCandidatesSkipOfflineRevokedAndUnboundMachines(t *testing.T) {
	f := newFixture()
	offline := f.machine(t, "offline", 8*gib)
	f.links.up[offline] = false
	revoked := f.machine(t, "revoked", 8*gib)
	if err := f.svc.RevokeDataplane(context.Background(), caller(t, admin, ws1), revoked); err != nil {
		t.Fatal(err)
	}
	f.links.up[revoked] = true
	unbound := f.machine(t, "unbound", 8*gib)
	delete(f.graph.tuples, boundTuple(ws1, unbound))
	online := f.machine(t, "online", gib)
	got, err := f.svc.Candidates(context.Background(), ws1)
	if err != nil || !slices.Equal(ids(got), []string{online}) {
		t.Fatalf("candidates %v, %v; want %s", ids(got), err, online)
	}
}

func TestCandidatesSkipAMachineThatRunsNoMCPServers(t *testing.T) {
	f := newFixture()
	harness := f.machine(t, "harness", 8*gib)
	mcp := f.machine(t, "mcp", gib)
	f.svc.d.Roles = rolesOf{harness: {"harness"}}
	got, err := f.svc.Candidates(context.Background(), ws1)
	if err != nil || !slices.Equal(ids(got), []string{mcp}) {
		t.Fatalf("candidates %v, %v; want %s", ids(got), err, mcp)
	}
}

// A machine whose capacity pull keeps failing keeps its last report, which
// placement stops going by after about three lease renewals.
func TestCandidatesSkipAMachineWhoseReportIsStale(t *testing.T) {
	f := newFixture()
	old := f.machine(t, "old", 8*gib)
	f.now = f.now.Add(capacityFresh + time.Second)
	fresh := f.machine(t, "fresh", gib)
	got, err := f.svc.Candidates(context.Background(), ws1)
	if err != nil || !slices.Equal(ids(got), []string{fresh}) {
		t.Fatalf("candidates %v, %v; want %s, not %s", ids(got), err, fresh, old)
	}
	f.now = f.now.Add(capacityFresh + time.Second)
	_, err = f.svc.Candidates(context.Background(), ws1)
	noMachine(t, err, "have not reported their memory for over 30s")
}

func TestCandidatesWithNoMachineConnectedSaySo(t *testing.T) {
	f := newFixture()
	id := f.machine(t, "away", 8*gib)
	f.links.up[id] = false
	_, err := f.svc.Candidates(context.Background(), ws1)
	noMachine(t, err, "none of the workspace's machines that run MCP servers is connected")
	_, err = newFixture().svc.Candidates(context.Background(), ws1)
	noMachine(t, err, "none of the workspace's machines that run MCP servers is connected")
}

func TestCandidatesSkipAMachineThatReportsNoMemory(t *testing.T) {
	f := newFixture()
	old := f.machine(t, "old", 0)
	f.report(old, nil)
	_, err := f.svc.Candidates(context.Background(), ws1)
	noMachine(t, err, "report no memory")
}

func TestCandidatesAreUndecidedWhenTheGraphIsDown(t *testing.T) {
	f := newFixture()
	f.machine(t, "box", 8*gib)
	f.graph.down = true
	_, err := f.svc.Candidates(context.Background(), ws1)
	if err == nil || errors.Is(err, api.ErrNoMachine) {
		t.Fatalf("err %v, want the graph's", err)
	}
}

func TestAMachineThatRunsNoMCPServersIsNeitherChosenNorUsable(t *testing.T) {
	f := newFixture()
	id := f.machine(t, "harness", 8*gib)
	f.svc.d.Roles = rolesOf{id: {"harness"}}
	if err := f.svc.Choose(context.Background(), caller(t, admin, ws1), id); !errors.Is(err, api.ErrNotChoosable) {
		t.Fatalf("choose: %v", err)
	}
	if err := f.svc.Usable(context.Background(), ws1, id); !errors.Is(err, api.ErrUnavailable) || errors.Is(err, api.ErrNotConnected) {
		t.Fatalf("usable: %v", err)
	}
}

func TestOnlyWhoManagesTheMachinesRunsAConnectionOnAnyOfThem(t *testing.T) {
	f := newFixture()
	if err := f.svc.ChooseAny(context.Background(), caller(t, admin, ws1)); err != nil {
		t.Fatalf("admin: %v", err)
	}
	if err := f.svc.ChooseAny(context.Background(), caller(t, "member-1", ws1)); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("member: %v", err)
	}
	f.graph.down = true
	if err := f.svc.ChooseAny(context.Background(), caller(t, admin, ws1)); err == nil || errors.Is(err, authz.ErrDenied) {
		t.Fatalf("graph down: %v", err)
	}
	f.svc.d.Off, f.graph.down = true, false
	if err := f.svc.ChooseAny(context.Background(), caller(t, admin, ws1)); !errors.Is(err, api.ErrNotChoosable) {
		t.Fatalf("off: %v", err)
	}
}

// Who may not put a connection on a machine may not take it off either; a
// revoked machine keeps nothing there.
func TestOnlyWhoManagesAMachineMovesAConnectionOffIt(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	id := f.machine(t, "box", 8*gib)
	for _, from := range []string{id, ""} {
		if err := f.svc.Leave(ctx, caller(t, admin, ws1), from); err != nil {
			t.Fatalf("admin off %q: %v", from, err)
		}
		if err := f.svc.Leave(ctx, caller(t, "member-1", ws1), from); !errors.Is(err, authz.ErrDenied) {
			t.Fatalf("member off %q: %v", from, err)
		}
	}
	f.svc.d.Off = true
	if err := f.svc.Leave(ctx, caller(t, "member-1", ws1), id); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("member off a machine of a deployment without data planes now: %v", err)
	}
	f.svc.d.Off, f.graph.down = false, true
	if err := f.svc.Leave(ctx, caller(t, admin, ws1), id); err == nil || errors.Is(err, authz.ErrDenied) {
		t.Fatalf("graph down: %v", err)
	}
	f.graph.down = false
	if err := f.svc.RevokeDataplane(ctx, caller(t, admin, ws1), id); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Leave(ctx, caller(t, "member-1", ws1), id); err != nil {
		t.Fatalf("member off a revoked machine: %v", err)
	}
}

func TestAMachineRecordsTheCapacityItReports(t *testing.T) {
	f := newFixture()
	id := f.join(t, "box").ID
	c := &api.Capacity{MemoryTotalBytes: 8 * gib, MemoryAvailableBytes: 5 * gib, DefaultMemoryBytes: gib, CPUs: 2}
	if err := f.svc.Hello(context.Background(), domain.Dataplane{ID: id, WorkspaceID: ws1}, domain.Hello{Name: "box", Capacity: c}); err != nil {
		t.Fatal(err)
	}
	if f.free(t, id) != 5*gib {
		t.Fatalf("hello capacity not recorded")
	}
	if err := f.svc.Alive(context.Background(), ws1, id, &api.Capacity{MemoryTotalBytes: 8 * gib, MemoryAvailableBytes: 3 * gib, DefaultMemoryBytes: gib}); err != nil {
		t.Fatal(err)
	}
	if f.free(t, id) != 3*gib {
		t.Fatalf("refreshed capacity not recorded")
	}
	if err := f.svc.Alive(context.Background(), ws1, id, nil); err != nil || f.free(t, id) != 3*gib {
		t.Fatalf("a renewal without a report kept nothing: %v", err)
	}
}

// rolesOf gives listed machines their roles; any other runs MCP servers.
type rolesOf map[string][]string

func (r rolesOf) Has(d domain.Dataplane, role string) bool {
	roles, ok := r[d.ID]
	if !ok {
		return role == api.RoleMCP
	}
	for _, have := range roles {
		if have == role {
			return true
		}
	}
	return false
}
