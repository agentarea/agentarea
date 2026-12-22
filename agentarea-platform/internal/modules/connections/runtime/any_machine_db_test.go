package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

const gib = int64(1) << 30

// committedOn is the memory an instance is bound to its machine with; -1
// when it is bound with none.
func (g *dbRig) committedOn(id uuid.UUID) int64 {
	g.t.Helper()
	var n *int64
	g.scan(`SELECT (SELECT memory_bytes FROM mcp_runtime_instances WHERE instance_id = $1)`, []any{id}, &n)
	if n == nil {
		return -1
	}
	return *n
}

// limited sets the memory limit of an instance's spec.
func (g *dbRig) limited(id uuid.UUID, limit string) {
	g.t.Helper()
	g.exec(`UPDATE mcp_server_instances SET json_spec = jsonb_build_object('image', 'ghcr.io/acme/mcp:1', 'resources',
		jsonb_build_object('limits', jsonb_build_object('memory', $2::text))) WHERE id = $1`, id, limit)
}

func TestAConnectionOnAnyMachineRunsOnTheOnePlacementPicks(t *testing.T) {
	small, big := uuid.NewString(), uuid.NewString()
	g, fm, rec, _ := newMachineRig(t, small, big)
	g.machineRow(small)
	g.machineRow(big)
	fm.cands = []dataplanesapi.Candidate{candidate(small, 8*gib, 2*gib, gib/2), candidate(big, 8*gib, 6*gib, gib/2)}
	id := g.instance()
	g.runOnAny(id)
	adm, err := g.admit(id)
	if err != nil {
		t.Fatal(err)
	}
	if !adm.Remote || !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(big)) || g.boundMachine(id) != big {
		t.Fatalf("admission %+v bound %q", adm, g.boundMachine(id))
	}
	if got := g.committedOn(id); got != gib/2 {
		t.Fatalf("committed %d; a server without a limit takes the machine's default", got)
	}
	if creates, _ := g.backend.counts(); creates != 0 || len(rec.transitions) != 0 || rec.hooked != 0 {
		t.Fatalf("the platform ran or metered it: creates %d, %v, hooked %d", creates, rec.transitions, rec.hooked)
	}
}

func TestAnyMachineCommitsTheServersMemoryLimit(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	g.machineRow(m)
	fm.cands = []dataplanesapi.Candidate{candidate(m, 64*gib, 64*gib, gib)}
	for limit, want := range map[string]int64{"1g": gib, "512Mi": 512 << 20, "300m": 300 << 20} {
		id := g.instance()
		g.limited(id, limit)
		g.runOnAny(id)
		if _, err := g.admit(id); err != nil {
			t.Fatal(err)
		}
		if got := g.committedOn(id); got != want {
			t.Fatalf("limit %s committed %d, want %d", limit, got, want)
		}
	}
}

// A machine's report lags the workloads just placed on it: what the control
// plane committed to it keeps a burst of starts within its memory.
func TestABurstOfStartsNeverCommitsMoreThanAMachineHas(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	g.machineRow(m)
	fm.cands = []dataplanesapi.Candidate{candidate(m, 4*gib, 4*gib, gib)}
	for i := range 5 {
		id := g.instance()
		g.limited(id, "1g")
		g.runOnAny(id)
		inst, err := g.r.loadContainer(context.Background(), id.String())
		if err != nil {
			t.Fatal(err)
		}
		err = g.r.place(context.Background(), inst)
		if i < 4 && (err != nil || g.boundMachine(id) != m) {
			t.Fatalf("start %d: %v bound %q", i, err, g.boundMachine(id))
		}
		var none *NoDataplaneError
		if i == 4 && (!errors.As(err, &none) || !strings.Contains(err.Error(), "no connected machine has 1.0 GiB free; the most is 0.0 GiB")) {
			t.Fatalf("the fifth start on a full machine: %v", err)
		}
	}
}

func TestStartsAtTheSameMomentNeverCommitMoreThanAMachineHas(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	g.machineRow(m)
	fm.cands = []dataplanesapi.Candidate{candidate(m, 3*gib, 3*gib, gib)}
	var insts []*instance
	for range 6 {
		id := g.instance()
		g.limited(id, "1g")
		g.runOnAny(id)
		inst, err := g.r.loadContainer(context.Background(), id.String())
		if err != nil {
			t.Fatal(err)
		}
		insts = append(insts, inst)
	}
	var wg sync.WaitGroup
	errs := make(chan error, len(insts))
	for _, inst := range insts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- g.r.place(context.Background(), inst)
		}()
	}
	wg.Wait()
	close(errs)
	placed := 0
	for err := range errs {
		var none *NoDataplaneError
		switch {
		case err == nil:
			placed++
		case !errors.As(err, &none):
			t.Fatalf("err %v", err)
		}
	}
	var committed int64
	g.scan(`SELECT COALESCE(SUM(memory_bytes), 0) FROM mcp_runtime_instances WHERE dataplane_id = $1`, []any{m}, &committed)
	if placed == 0 || placed > 3 || committed != int64(placed)*gib {
		t.Fatalf("%d placed, %d bytes committed on a machine of 3 GiB", placed, committed)
	}
}

func TestNoMachineFittingIsAnErrorNeverThePlatform(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	fm.cands = []dataplanesapi.Candidate{candidate(m, 8*gib, 2*gib, gib)}
	id := g.instance()
	g.limited(id, "4g")
	g.runOnAny(id)
	_, err := g.admit(id)
	var none *NoDataplaneError
	if !errors.As(err, &none) || !strings.Contains(err.Error(), "no connected machine has 4.0 GiB free") {
		t.Fatalf("err %v", err)
	}
	fm.cands, fm.candErr = nil, fmt.Errorf("%w: none of the workspace's machines that run MCP servers is connected", dataplanesapi.ErrNoMachine)
	if _, err := g.admit(id); !errors.As(err, &none) || !strings.Contains(err.Error(), "is connected") {
		t.Fatalf("err %v", err)
	}
	if creates, _ := g.backend.counts(); creates != 0 || g.boundMachine(id) != "" || len(fm.backends) != 0 {
		t.Fatalf("started elsewhere: platform creates %d, bound %q", creates, g.boundMachine(id))
	}
}

func TestAnUndecidedPickRefusesPlacement(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	fm.down = true
	id := g.instance()
	g.runOnAny(id)
	if _, err := g.admit(id); err == nil {
		t.Fatal("placed without the graph")
	}
	if creates, _ := g.backend.counts(); creates != 0 {
		t.Fatal("fell back to the platform")
	}
}

func TestAWorkloadOnAnyMachineStaysThereUntilItStopsThenMayGoElsewhere(t *testing.T) {
	a, b := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, a, b)
	g.machineRow(a)
	g.machineRow(b)
	fm.cands = []dataplanesapi.Candidate{candidate(a, 8*gib, 8*gib, gib)}
	id := g.instance()
	g.runOnAny(id)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	fm.cands = []dataplanesapi.Candidate{candidate(b, 8*gib, 8*gib, gib)}
	adm, err := g.admit(id)
	if err != nil || !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(a)) || g.boundMachine(id) != a {
		t.Fatalf("a live workload moved: %+v %v bound %q", adm, err, g.boundMachine(id))
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	if err := g.r.Retire(context.Background(), id.String()); err != nil {
		t.Fatal(err)
	}
	if g.committedOn(id) != -1 {
		t.Fatal("a stopped workload still holds its machine's memory")
	}
	adm, err = g.admit(id)
	if err != nil || !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(b)) || g.boundMachine(id) != b {
		t.Fatalf("after it stopped: %+v %v bound %q", adm, err, g.boundMachine(id))
	}
}

func TestAWorkloadOnAnyMachineWhoseMachineIsRevokedStartsOnAnother(t *testing.T) {
	gone, other := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, gone, other)
	g.machineRow(gone)
	g.machineRow(other)
	fm.cands = []dataplanesapi.Candidate{candidate(gone, 8*gib, 8*gib, gib)}
	id := g.instance()
	g.runOnAny(id)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	fm.revoked, fm.cands = []string{gone}, []dataplanesapi.Candidate{candidate(other, 8*gib, 8*gib, gib)}
	adm, err := g.admit(id)
	if err != nil || !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(other)) || g.boundMachine(id) != other {
		t.Fatalf("%+v %v bound %q", adm, err, g.boundMachine(id))
	}
	if creates, _ := g.backend.counts(); creates != 0 {
		t.Fatal("fell back to the platform")
	}
}

// A workload that did not start holds none of its machine's memory.
func TestAFailedStartGivesItsMemoryBack(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	g.machineRow(m)
	fm.cands = []dataplanesapi.Candidate{candidate(m, 8*gib, 8*gib, gib)}
	fm.backends[m] = &fakeMachine{id: m, fakeBackend: fakeBackend{statuses: []statusReply{{err: workload.ErrNotFound}},
		createErr: errors.New("no such image")}}
	broken := g.instance()
	g.limited(broken, "6g")
	g.runOnAny(broken)
	if _, err := g.admit(broken); err == nil {
		t.Fatal("a broken image started")
	}
	delete(fm.backends, m)
	next := g.instance()
	g.limited(next, "4g")
	g.runOnAny(next)
	if _, err := g.admit(next); err != nil {
		t.Fatalf("a failed start still holds the machine's memory: %v", err)
	}
}

// A machine at its container limit is waited for, like one without memory.
func TestAMachineAtItsContainerLimitIsWaitedForWithoutABackoff(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	fm.backends[m] = &fakeMachine{id: m, fakeBackend: fakeBackend{statuses: []statusReply{{err: workload.ErrNotFound}},
		createErr: &workload.NoRoomError{Limit: 50}}}
	id := g.instanceOn(m)
	for range 2 {
		_, err := g.admit(id)
		full, ok := errors.AsType[interface {
			error
			NoCapacity() bool
		}](err)
		if !ok || !full.NoCapacity() {
			t.Fatalf("err = %v, want one that says it waits for room", err)
		}
	}
	if err := g.r.startBackoff(id.String()); err != nil {
		t.Fatalf("a full machine held the workload back: %v", err)
	}
}

// A server that runs keeps its memory though its machine did not answer about it.
func TestAWorkloadThatMayStillRunKeepsItsMemory(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	g.machineRow(m)
	fm.cands = []dataplanesapi.Candidate{candidate(m, 8*gib, 8*gib, gib)}
	fm.backends[m] = &fakeMachine{id: m, fakeBackend: fakeBackend{statuses: []statusReply{
		{err: workload.ErrNotFound}, {status: "running"}, {err: errors.New("docker inspect timed out")}}}}
	id := g.instance()
	g.limited(id, "6g")
	g.runOnAny(id)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	if _, err := g.admit(id); err == nil {
		t.Fatal("a call went through without a look at the server")
	}
	if got := g.committedOn(id); got != 6*gib {
		t.Fatalf("committed %d for a server that may still run", got)
	}
}

func TestAMachineAtItsContainerLimitIsPassedOverForOneWithRoom(t *testing.T) {
	big, small := uuid.NewString(), uuid.NewString()
	g, fm, _, _ := newMachineRig(t, big, small)
	g.machineRow(big)
	g.machineRow(small)
	fm.cands = []dataplanesapi.Candidate{candidate(big, 64*gib, 64*gib, gib), candidate(small, 4*gib, 4*gib, gib)}
	refusing := func(id string) *fakeMachine {
		return &fakeMachine{id: id, fakeBackend: fakeBackend{statuses: []statusReply{{err: workload.ErrNotFound}},
			createErr: &workload.NoRoomError{Limit: 50}}}
	}
	fm.backends[big] = refusing(big)
	id := g.instance()
	g.runOnAny(id)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	if g.boundMachine(id) != small {
		t.Fatalf("bound to %q, want the machine with room", g.boundMachine(id))
	}

	fm.backends[small] = refusing(small)
	waits := g.instance()
	g.runOnAny(waits)
	if _, err := g.admit(waits); !full(err) {
		t.Fatalf("every machine is full: err = %v, want one that waits for room", err)
	}
	if g.boundMachine(waits) != "" {
		t.Fatal("a server no machine took holds one")
	}
}
