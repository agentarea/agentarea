package runtime

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

func TestAConnectionOnAnyMachineRunsOnTheOnePlacementPicks(t *testing.T) {
	m := uuid.NewString()
	g, fm, rec, _ := newMachineRig(t, m)
	g.machineRow(m)
	fm.pick = m
	id := g.instance()
	g.runOnAny(id)
	adm, err := g.admit(id)
	if err != nil {
		t.Fatal(err)
	}
	if !adm.Remote || !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(m)) || g.boundMachine(id) != m {
		t.Fatalf("admission %+v bound %q", adm, g.boundMachine(id))
	}
	if !slices.Equal(fm.needs, []int64{0}) {
		t.Fatalf("asked for %v; a server without a limit takes each machine's default", fm.needs)
	}
	if creates, _ := g.backend.counts(); creates != 0 || len(rec.transitions) != 0 || rec.hooked != 0 {
		t.Fatalf("the platform ran or metered it: creates %d, %v, hooked %d", creates, rec.transitions, rec.hooked)
	}
}

func TestAnyMachineIsAskedForTheServersMemoryLimit(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	g.machineRow(m)
	fm.pick = m
	for limit, want := range map[string]int64{"1g": 1 << 30, "512Mi": 512 << 20, "300m": 300 << 20} {
		id := g.instance()
		g.exec(`UPDATE mcp_server_instances SET json_spec = jsonb_build_object('image', 'ghcr.io/acme/mcp:1', 'resources',
			jsonb_build_object('limits', jsonb_build_object('memory', $2::text))) WHERE id = $1`, id, limit)
		g.runOnAny(id)
		fm.needs = nil
		if _, err := g.admit(id); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(fm.needs, []int64{want}) {
			t.Fatalf("limit %s asked for %v, want %d", limit, fm.needs, want)
		}
	}
}

func TestNoMachineFittingIsAnErrorNeverThePlatform(t *testing.T) {
	m := uuid.NewString()
	g, fm, _, _ := newMachineRig(t, m)
	fm.pickErr = fmt.Errorf("%w: no connected machine has 4.0 GiB free; the most is 2.0 GiB, on box", dataplanesapi.ErrNoMachine)
	id := g.instance()
	g.runOnAny(id)
	_, err := g.admit(id)
	var none *NoDataplaneError
	if !errors.As(err, &none) || !strings.Contains(err.Error(), "no connected machine has 4.0 GiB free") {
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
	fm.pick = a
	id := g.instance()
	g.runOnAny(id)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	fm.pick = b
	adm, err := g.admit(id)
	if err != nil || !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(a)) || g.boundMachine(id) != a || len(fm.needs) != 1 {
		t.Fatalf("a live workload moved: %+v %v bound %q, picks %v", adm, err, g.boundMachine(id), fm.needs)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	if err := g.r.Retire(context.Background(), id.String()); err != nil {
		t.Fatal(err)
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
	fm.pick = gone
	id := g.instance()
	g.runOnAny(id)
	if _, err := g.admit(id); err != nil {
		t.Fatal(err)
	}
	g.exec(`DELETE FROM mcp_runtime_request_leases WHERE instance_id = $1`, id)
	fm.revoked, fm.pick = []string{gone}, other
	adm, err := g.admit(id)
	if err != nil || !strings.HasPrefix(adm.Upstream, dataplanesapi.BaseURL(other)) || g.boundMachine(id) != other {
		t.Fatalf("%+v %v bound %q", adm, err, g.boundMachine(id))
	}
	if creates, _ := g.backend.counts(); creates != 0 {
		t.Fatal("fell back to the platform")
	}
}
