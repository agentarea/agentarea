package api

import (
	"errors"
	"strings"
	"testing"
)

const gib = int64(1) << 30

func candidate(id string, total, available, def int64) Candidate {
	return Candidate{ID: id, Name: id, Capacity: Capacity{MemoryTotalBytes: total, MemoryAvailableBytes: available, DefaultMemoryBytes: def}}
}

func noMachine(t *testing.T, err error, want string) {
	t.Helper()
	if !errors.Is(err, ErrNoMachine) || !strings.Contains(err.Error(), want) {
		t.Fatalf("err %v, want ErrNoMachine saying %q", err, want)
	}
}

func TestFittestTakesTheMachineWithTheMostFreeMemoryThatFits(t *testing.T) {
	cands := []Candidate{candidate("small", 16*gib, 2*gib, gib), candidate("big", 16*gib, 6*gib, gib), candidate("middle", 16*gib, 4*gib, gib)}
	got, need, err := Fittest(cands, gib, nil)
	if err != nil || got.ID != "big" || need != gib {
		t.Fatalf("picked %q needing %d, %v; want big needing 1 GiB", got.ID, need, err)
	}
}

func TestFittestSkipsAMachineWhoseFreeMemoryDoesNotCoverTheLimit(t *testing.T) {
	got, _, err := Fittest([]Candidate{candidate("small", 16*gib, gib, gib), candidate("fits", 16*gib, 3*gib, gib)}, 2*gib, nil)
	if err != nil || got.ID != "fits" {
		t.Fatalf("picked %q, %v; want fits", got.ID, err)
	}
}

func TestFittestSizesAWorkloadWithoutALimitByEachMachinesDefault(t *testing.T) {
	got, need, err := Fittest([]Candidate{candidate("tight", 8*gib, 3*gib, 4*gib), candidate("roomy", 16*gib, 2*gib, gib/2)}, 0, nil)
	if err != nil || got.ID != "roomy" || need != gib/2 {
		t.Fatalf("picked %q needing %d, %v; want roomy needing 512 MiB", got.ID, need, err)
	}
}

// A report lags the workloads just started on a machine: what the control
// plane committed to it lowers its free memory below what it reported.
func TestFittestCountsTheMemoryCommittedSinceTheMachineReported(t *testing.T) {
	cands := []Candidate{candidate("busy", 8*gib, 8*gib, gib), candidate("quiet", 8*gib, 4*gib, gib)}
	got, _, err := Fittest(cands, gib, map[string]int64{"busy": 6 * gib})
	if err != nil || got.ID != "quiet" {
		t.Fatalf("picked %q, %v; want quiet", got.ID, err)
	}
	_, _, err = Fittest(cands[:1], 3*gib, map[string]int64{"busy": 6 * gib})
	noMachine(t, err, "no connected machine has 3.0 GiB free; the most is 2.0 GiB, on busy")
	_, _, err = Fittest(cands[:1], gib, map[string]int64{"busy": 10 * gib})
	noMachine(t, err, "the most is 0.0 GiB, on busy")
}

func TestFittestNeverFallsBackWhenNoMachineFits(t *testing.T) {
	_, _, err := Fittest([]Candidate{candidate("small", 16*gib, 2*gib, gib)}, 4*gib, nil)
	noMachine(t, err, "no connected machine has 4.0 GiB free; the most is 2.0 GiB, on small")
	_, _, err = Fittest(nil, gib, nil)
	noMachine(t, err, "no machine")
}

// Only a machine that could hold the workload once others stop is worth
// waiting for.
func TestFittestTellsAFullMachineFromOneTooSmall(t *testing.T) {
	busy := []Candidate{candidate("box", 8*gib, gib, gib)}
	if _, _, err := Fittest(busy, 2*gib, nil); !errors.Is(err, ErrNoRoom) {
		t.Errorf("full: %v, want ErrNoRoom", err)
	}
	if _, _, err := Fittest(busy, 16*gib, nil); !errors.Is(err, ErrNoMachine) || errors.Is(err, ErrNoRoom) {
		t.Errorf("too small: %v, want ErrNoMachine and not ErrNoRoom", err)
	}
}
