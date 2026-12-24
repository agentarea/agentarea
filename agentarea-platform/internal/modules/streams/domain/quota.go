package domain

// DailyLimits are how many events one source, and one workspace over all its sources, may bring
// in 24 hours; 0 is no limit.
type DailyLimits struct {
	Source    int
	Workspace int
}

// DailyUse is what a source and its workspace brought in the last 24 hours, and which of them the
// event would take past its limit.
type DailyUse struct {
	Source        int
	SourceOver    bool
	Workspace     int
	WorkspaceOver bool
}

// Refused is whether the event is over a limit.
func (u DailyUse) Refused() bool { return u.SourceOver || u.WorkspaceOver }
