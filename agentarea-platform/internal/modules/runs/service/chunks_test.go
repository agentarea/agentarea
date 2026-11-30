package service

import (
	"context"
	"runtime"
	"strings"
	"testing"

	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
)

func TestChunkPublisherSendsTheWholeReplyWithoutCopyingItPerDelta(t *testing.T) {
	ev := &fakeEvents{}
	s := New(Deps{Events: ev, Log: quiet()})
	publish := s.chunkPublisher(context.Background(), "t1", "e1", 1, true)
	delta := strings.Repeat("x", 16)
	const deltas = 4096 // 64 KiB in 16-byte deltas

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := range deltas {
		publish(modelsapi.Chunk{Delta: delta, Index: i})
	}
	publish(modelsapi.Chunk{Index: deltas, Final: true})
	runtime.ReadMemStats(&after)

	last := ev.broadcast[len(ev.broadcast)-1].Data
	if got := last["chunk"].(string); len(got) != deltas*16 || last["is_final"] != true {
		t.Fatalf("final chunk carries %d bytes, final=%v", len(got), last["is_final"])
	}
	// Copying the reply on every delta allocated ~140 MB here; a builder stays near the reply's size.
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 16<<20 {
		t.Fatalf("publishing a 64 KiB reply allocated %d MB", grew>>20)
	}
}
