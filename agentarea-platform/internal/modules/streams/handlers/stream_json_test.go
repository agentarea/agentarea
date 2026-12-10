package handlers

import (
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

func TestAStreamSaysWhenAndWhatItLastReceived(t *testing.T) {
	quiet := streamOut(domain.Stream{ID: "s"})
	if quiet.LastEventAt != nil || quiet.LastEventSummary != nil {
		t.Fatalf("a stream with no events has a last event: %+v", quiet)
	}
	at := time.Date(2026, 12, 11, 9, 30, 0, 0, time.FixedZone("x", 3*3600))
	line := "Jensen Huang says Nvidia will…"
	busy := streamOut(domain.Stream{ID: "s", LastEvent: &domain.LastEvent{ReceivedAt: at, Summary: &line}})
	if busy.LastEventAt == nil || !busy.LastEventAt.Equal(at) || busy.LastEventAt.Location() != time.UTC {
		t.Fatalf("last event at %v, want %v in UTC", busy.LastEventAt, at)
	}
	if busy.LastEventSummary == nil || *busy.LastEventSummary != line {
		t.Fatalf("last event summary %v", busy.LastEventSummary)
	}
}
