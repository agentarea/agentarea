package service

import (
	"context"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

// The capacity a machine reports in its hello and at a renewal is what
// placement reads of it; a renewal without a report keeps the last.
func TestCandidatesReadTheCapacityAMachineReports(t *testing.T) {
	p := testPools(t)
	svc, ws := dbService(t, p, 4)
	ctx := context.Background()
	j, err := svc.Join(ctx, domain.JoinRequest{Token: dbToken(t, svc, ws), Name: "box"})
	if err != nil {
		t.Fatal(err)
	}
	svc.d.Links.(*fakeLinks).up[j.ID] = true
	free := func(want int64) {
		t.Helper()
		got, err := svc.Candidates(ctx, ws)
		if err != nil || len(got) != 1 || got[0].ID != j.ID || got[0].Capacity.MemoryAvailableBytes != want {
			t.Fatalf("candidates %+v, %v; want %s with %d free", got, err, j.ID, want)
		}
	}
	hello := domain.Hello{Name: "box", Capacity: &api.Capacity{MemoryTotalBytes: 8 * gib, MemoryAvailableBytes: 3 * gib, DefaultMemoryBytes: gib, CPUs: 2}}
	if err := svc.Hello(ctx, domain.Dataplane{ID: j.ID, WorkspaceID: ws}, hello); err != nil {
		t.Fatal(err)
	}
	free(3 * gib)
	if err := svc.Alive(ctx, ws, j.ID, &api.Capacity{MemoryTotalBytes: 8 * gib, MemoryAvailableBytes: 2 * gib, DefaultMemoryBytes: gib}); err != nil {
		t.Fatal(err)
	}
	free(2 * gib)
	if err := svc.Alive(ctx, ws, j.ID, nil); err != nil {
		t.Fatal(err)
	}
	free(2 * gib)
}
