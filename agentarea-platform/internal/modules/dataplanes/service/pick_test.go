package service

import (
	"context"
	"errors"
	"strings"
	"testing"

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
	for i := range f.store.planes {
		if f.store.planes[i].d.ID == id {
			f.store.planes[i].d.Capacity = c
			f.store.planes[i].d.CapacityAt = &f.now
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

func TestPickTakesTheMachineWithTheMostFreeMemoryThatFits(t *testing.T) {
	f := newFixture()
	f.machine(t, "small", 2*gib)
	big := f.machine(t, "big", 6*gib)
	f.machine(t, "middle", 4*gib)
	got, err := f.svc.Pick(context.Background(), ws1, gib)
	if err != nil || got != big {
		t.Fatalf("picked %q, %v; want %s", got, err, big)
	}
	if free := f.free(t, big); free != 5*gib {
		t.Fatalf("free after the pick %d, want %d", free, 5*gib)
	}
}

func TestPickSkipsAMachineWhoseFreeMemoryDoesNotCoverTheLimit(t *testing.T) {
	f := newFixture()
	f.machine(t, "small", gib)
	fits := f.machine(t, "fits", 3*gib)
	got, err := f.svc.Pick(context.Background(), ws1, 2*gib)
	if err != nil || got != fits {
		t.Fatalf("picked %q, %v; want %s", got, err, fits)
	}
}

func TestPickSizesAWorkloadWithoutALimitByEachMachinesDefault(t *testing.T) {
	f := newFixture()
	tight := f.machine(t, "tight", 3*gib)
	f.report(tight, &api.Capacity{MemoryTotalBytes: 8 * gib, MemoryAvailableBytes: 3 * gib, DefaultMemoryBytes: 4 * gib})
	roomy := f.machine(t, "roomy", 2*gib)
	got, err := f.svc.Pick(context.Background(), ws1, 0)
	if err != nil || got != roomy {
		t.Fatalf("picked %q, %v; want %s", got, err, roomy)
	}
	if free := f.free(t, roomy); free != 2*gib-gib/2 {
		t.Fatalf("free after the pick %d", free)
	}
}

func TestPickSkipsOfflineRevokedAndUnboundMachines(t *testing.T) {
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
	got, err := f.svc.Pick(context.Background(), ws1, gib/2)
	if err != nil || got != online {
		t.Fatalf("picked %q, %v; want %s", got, err, online)
	}
}

func TestPickSkipsAMachineThatRunsNoMCPServers(t *testing.T) {
	f := newFixture()
	harness := f.machine(t, "harness", 8*gib)
	mcp := f.machine(t, "mcp", gib)
	f.svc.d.Roles = rolesOf{harness: {"harness"}}
	got, err := f.svc.Pick(context.Background(), ws1, gib/2)
	if err != nil || got != mcp {
		t.Fatalf("picked %q, %v; want %s", got, err, mcp)
	}
}

func TestPickNeverFallsBackWhenNoMachineFits(t *testing.T) {
	f := newFixture()
	f.machine(t, "small", 2*gib)
	_, err := f.svc.Pick(context.Background(), ws1, 4*gib)
	noMachine(t, err, "no connected machine has 4.0 GiB free; the most is 2.0 GiB, on small")
}

func TestPickWithNoMachineConnectedSaysSo(t *testing.T) {
	f := newFixture()
	id := f.machine(t, "away", 8*gib)
	f.links.up[id] = false
	_, err := f.svc.Pick(context.Background(), ws1, gib)
	noMachine(t, err, "none of the workspace's machines that run MCP servers is connected")
	_, err = newFixture().svc.Pick(context.Background(), ws1, gib)
	noMachine(t, err, "none of the workspace's machines that run MCP servers is connected")
}

func TestPickSkipsAMachineThatReportsNoMemory(t *testing.T) {
	f := newFixture()
	old := f.machine(t, "old", 0)
	f.report(old, nil)
	_, err := f.svc.Pick(context.Background(), ws1, gib)
	noMachine(t, err, "report no memory")
}

func TestPickIsUndecidedWhenTheGraphIsDown(t *testing.T) {
	f := newFixture()
	f.machine(t, "box", 8*gib)
	f.graph.down = true
	_, err := f.svc.Pick(context.Background(), ws1, gib)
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
