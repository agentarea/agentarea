package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

// AppVersions are the published files of apps the platform serves itself.
type AppVersions struct{}

// Publish makes files the app's next version and the live one; the caller holds the instance's lock.
func (AppVersions) Publish(ctx context.Context, s db.Session, id uuid.UUID, files map[string]string, note, by, author string, now time.Time) (int, error) {
	raw, err := json.Marshal(files)
	if err != nil {
		return 0, err
	}
	q, ws := New(s.Q()), s.Workspace().ID()
	if err := q.RetireAppVersion(ctx, RetireAppVersionParams{InstanceID: id, WorkspaceID: ws}); err != nil {
		return 0, err
	}
	n, err := q.InsertAppVersion(ctx, InsertAppVersionParams{InstanceID: id, WorkspaceID: ws, Files: raw, Note: note, PublishedBy: by, AuthorID: author, Now: naive(now)})
	return int(n), err
}

// Use makes an earlier version live again, false when there is none; the caller holds the instance's lock.
func (AppVersions) Use(ctx context.Context, s db.Session, id uuid.UUID, version int32) (bool, error) {
	q, ws := New(s.Q()), s.Workspace().ID()
	if err := q.RetireAppVersion(ctx, RetireAppVersionParams{InstanceID: id, WorkspaceID: ws}); err != nil {
		return false, err
	}
	n, err := q.UseAppVersion(ctx, UseAppVersionParams{InstanceID: id, WorkspaceID: ws, Version: version})
	return n > 0, err
}

// Live is the app's live version, false when nothing is published.
func (AppVersions) Live(ctx context.Context, s db.Session, id uuid.UUID) (domain.AppVersion, bool, error) {
	r, err := New(s.Q()).LiveAppVersion(ctx, LiveAppVersionParams{InstanceID: id, WorkspaceID: s.Workspace().ID()})
	if IsNoRows(err) {
		return domain.AppVersion{}, false, nil
	}
	if err != nil {
		return domain.AppVersion{}, false, err
	}
	v := domain.AppVersion{Version: int(r.Version), Note: r.Note, AuthorID: r.AuthorID, Live: true}
	return v, true, json.Unmarshal(r.Files, &v.Files)
}

// List is the app's versions without their files, newest first.
func (AppVersions) List(ctx context.Context, s db.Session, id uuid.UUID) ([]domain.AppVersion, error) {
	rows, err := New(s.Q()).ListAppVersions(ctx, ListAppVersionsParams{InstanceID: id, WorkspaceID: s.Workspace().ID()})
	if err != nil {
		return nil, err
	}
	out := make([]domain.AppVersion, len(rows))
	for i, r := range rows {
		out[i] = domain.AppVersion{Version: int(r.Version), Note: r.Note, PublishedBy: r.PublishedBy, At: fromTimestamp(r.CreatedAt), Live: r.Live}
	}
	return out, nil
}
