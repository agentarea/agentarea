package app

import (
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams"
)

// streamEventDedupTTL is how long intake recognizes a repeat. It outlasts a daily event limit's
// window, which gives the last of its room back after 48 hours: a poll that waits for room starts
// its batch over, and what it brought before must still be known.
const streamEventDedupTTL = 72 * time.Hour

// eventsMissing names the streams ports the router fires through that have no implementation:
// without them every trigger firing would fail and be dead-lettered.
func eventsMissing(d streams.Deps) []string {
	var missing []string
	if d.Tasks == nil {
		missing = append(missing, "streams Tasks (runs task creation)")
	}
	if d.FiringTasks == nil {
		missing = append(missing, "streams FiringTasks (runs task reads)")
	}
	if d.Processors == nil {
		missing = append(missing, "sandbox processor runner (sandbox)")
	}
	return missing
}
