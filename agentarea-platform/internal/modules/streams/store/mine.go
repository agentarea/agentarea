package store

import (
	"context"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

// OpenAlerts lists what is still open in streams since since, newest first, at most limit; of the
// watched streams every event counts, of the others the kinds alert.*.
func (Streams) OpenAlerts(ctx context.Context, s db.Session, streams, watched []string, since time.Time, limit int32) ([]domain.OpenAlert, error) {
	rows, err := New(s.Q()).OpenAlerts(ctx, OpenAlertsParams{WorkspaceID: s.Workspace().ID(), StreamIds: uuids(streams),
		Watched: uuids(watched), Since: tz(since), Lim: limit})
	if err != nil {
		return nil, err
	}
	out := make([]domain.OpenAlert, len(rows))
	for i, r := range rows {
		out[i] = domain.OpenAlert{Newest: ToRecorded(r.StreamEvent), Times: r.Times, FirstAt: r.FirstAt.Time.UTC(), ResolvedSequence: r.ResolvedSequence}
	}
	return out, nil
}

// SourcesByIDs maps each id that is a source here to it, whichever stream holds it.
func (Streams) SourcesByIDs(ctx context.Context, s db.Session, ids []string) (map[string]domain.Source, error) {
	out := map[string]domain.Source{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := New(s.Q()).SourcesByIDs(ctx, SourcesByIDsParams{WorkspaceID: s.Workspace().ID(), Ids: uuids(ids)})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID.String()] = ToSource(r)
	}
	return out, nil
}
