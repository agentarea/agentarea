package service

import (
	"context"
	"sync"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

// A machine's reported capacity is stored, and two starts at once never
// reserve more of its memory than it has free.
func TestPicksAtOnceNeverReserveMoreThanAMachineHasFree(t *testing.T) {
	p := testPools(t)
	svc, ws := dbService(t, p, 4)
	ctx := context.Background()
	j, err := svc.Join(ctx, domain.JoinRequest{Token: dbToken(t, svc, ws), Name: "box"})
	if err != nil {
		t.Fatal(err)
	}
	hello := domain.Hello{Name: "box", Capacity: &api.Capacity{MemoryTotalBytes: 8 * gib, MemoryAvailableBytes: 3 * gib, DefaultMemoryBytes: gib, CPUs: 2}}
	if err := svc.Hello(ctx, domain.Dataplane{ID: j.ID, WorkspaceID: ws}, hello); err != nil {
		t.Fatal(err)
	}
	if err := svc.Alive(ctx, ws, j.ID, nil); err != nil {
		t.Fatal(err)
	}
	svc.d.Links.(*fakeLinks).up[j.ID] = true
	picked := make(chan error, 5)
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Pick(ctx, ws, gib)
			picked <- err
		}()
	}
	wg.Wait()
	close(picked)
	ok := 0
	for err := range picked {
		if err == nil {
			ok++
		}
	}
	if ok != 3 {
		t.Fatalf("%d picks of 1 GiB on a machine with 3 GiB free, want 3", ok)
	}
	if err := svc.Alive(ctx, ws, j.ID, &api.Capacity{MemoryTotalBytes: 8 * gib, MemoryAvailableBytes: 2 * gib, DefaultMemoryBytes: gib}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Pick(ctx, ws, 2*gib); err != nil {
		t.Fatalf("after a fresh report: %v", err)
	}
}
