package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store/storetest"
)

func TestLatestEventsIsEachStreamsNewestEventOfItsWorkspace(t *testing.T) {
	ctx := context.Background()
	pool := storetest.Pool(t)
	ws, other := storetest.Workspace(t, pool), storetest.Workspace(t, pool)
	busy, quiet := uuid.New(), uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []uuid.UUID{busy, quiet} {
		exec(`INSERT INTO streams (id, workspace_id, created_by, name, kind) VALUES ($1, $2, 'u1', $3, 'inbound')`, id, ws.ID(), id.String())
	}
	at := time.Now().UTC().Truncate(time.Second)
	event := func(workspace string, stream uuid.UUID, key string, received time.Time) {
		exec(`INSERT INTO stream_events (received_at, stream_id, event_id, event_key, kind, source, occurred_at, data, workspace_id, created_by)
			VALUES ($1, $2, $3, $4, 'item', 'test', $1, '{}'::jsonb, $5, 'u1')`, received, stream, uuid.New(), key, workspace)
	}
	event(ws.ID(), busy, "first", at.Add(-time.Hour))
	event(ws.ID(), busy, "second", at)
	event(other.ID(), busy, "elsewhere", at.Add(time.Hour))

	got, err := store.Streams{}.LatestEvents(ctx, db.NewSession(ws, pool), []string{busy.String(), quiet.String()})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("latest of %d streams, want 1: %v", len(got), got)
	}
	e := got[busy.String()]
	if e.EventKey != "second" || !e.ReceivedAt.Equal(at) {
		t.Fatalf("latest %q at %v, want second at %v", e.EventKey, e.ReceivedAt, at)
	}
}
