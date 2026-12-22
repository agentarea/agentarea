package api

import "fmt"

// Candidate is a machine a workload that runs on any of its workspace's
// machines may go to, with the capacity it last reported.
type Candidate struct {
	ID       string
	Name     string
	Capacity Capacity
}

// Fittest is the candidate with the most free memory that covers a
// workload's memoryBytes (0: each machine's default limit), and the memory
// the workload takes there (ADR-0077). A machine's free memory is the least
// of what it last reported available and its total less the memory the
// control plane has committed to its workloads (committed, by machine id):
// a report lags the workloads just started. ErrNoMachine (wrapped, saying
// why) when none fits; the workload never goes to the platform instead.
func Fittest(cands []Candidate, memoryBytes int64, committed map[string]int64) (Candidate, int64, error) {
	var best, most *Candidate
	var bestFree, mostFree, mostNeed, bestNeed int64
	possible := false
	for i := range cands {
		c := &cands[i]
		need := memoryBytes
		if need <= 0 {
			need = c.Capacity.DefaultMemoryBytes
		}
		possible = possible || c.Capacity.MemoryTotalBytes >= need
		free := min(c.Capacity.MemoryAvailableBytes, c.Capacity.MemoryTotalBytes-committed[c.ID])
		if most == nil || free > mostFree {
			most, mostFree, mostNeed = c, free, need
		}
		if free >= need && (best == nil || free > bestFree) {
			best, bestFree, bestNeed = c, free, need
		}
	}
	switch {
	case best != nil:
		return *best, bestNeed, nil
	case most != nil && !possible:
		return Candidate{}, 0, fmt.Errorf("%w: it needs %s, more than any connected machine has", ErrNoMachine, gibibytes(mostNeed))
	case most != nil:
		return Candidate{}, 0, fmt.Errorf("%w: no connected machine has %s free; the most is %s, on %s", ErrNoRoom,
			gibibytes(mostNeed), gibibytes(max(mostFree, 0)), most.Name)
	}
	return Candidate{}, 0, fmt.Errorf("%w: the workspace has no machine to run it on", ErrNoMachine)
}

func gibibytes(b int64) string { return fmt.Sprintf("%.1f GiB", float64(b)/(1<<30)) }
