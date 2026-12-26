package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

// DefaultMineTimeout is how long one workspace may hold up a read across all of them.
const DefaultMineTimeout = 5 * time.Second

// mineAtOnce is how many workspaces one /v1/me request reads at a time.
const mineAtOnce = 4

// Reasons a workspace is missing from a read across all of them.
const (
	// MissingNoAccess: the caller belongs to it and does not read its events.
	MissingNoAccess = "no_access"
	// MissingUnavailable: it could not be read now.
	MissingUnavailable = "unavailable"
)

// EnterFunc is p acting in the workspace ref names (Gate.EnterWorkspace).
type EnterFunc func(ctx context.Context, p authn.Principal, ref string) (authn.Caller, error)

// Missing is a workspace a read across workspaces left out, and why.
type Missing struct {
	WorkspaceID string
	Reason      string
}

// MineEvent is an event as a list across workspaces shows it: no body, but what a row says of it.
type MineEvent struct {
	domain.RecordedEvent
	Workspace scope.Workspace
	Stream    domain.Stream
	Summary   *string
	Line      domain.Line
	// SourceHost is the host its poll source reads; "" for any other.
	SourceHost string
	// source is the one that brought it; nil when none did or it is gone.
	source *domain.Source
}

// MineEvents is a page of events across workspaces, newest first. A page says nothing of the
// workspaces in Missing: what they have between its ends has to be read again.
type MineEvents struct {
	Events     []MineEvent
	NextBefore *int64
	Missing    []Missing
}

// MineAlert is an open alert: the newest event about it and the tally behind it.
type MineAlert struct {
	MineEvent
	Times            int64
	FirstAt          time.Time
	ResolvedSequence int64
}

// MineAlerts is what is open across workspaces, newest first; Truncated when there is more.
type MineAlerts struct {
	Alerts    []MineAlert
	Truncated bool
	Missing   []Missing
}

// MyEvents is the events of the streams p reads in every workspace it reads, or in the one
// workspace names, newest first before the sequence before: one sequence numbers the events of
// all workspaces, so it is the cursor of the merged list too.
func (s *Service) MyEvents(ctx context.Context, p authn.Principal, enter EnterFunc, workspace string, f domain.FeedFilter, before *int64, limit int) (MineEvents, error) {
	lists, missing, err := eachWorkspace(ctx, s, p, enter, workspace, func(ctx context.Context, sess db.Session, streams []domain.Stream) ([]MineEvent, error) {
		rows, err := s.ss.Feed(ctx, sess, f, streamIDs(streams), before, int32(limit)+1) //nolint:gosec // bounded by the route
		if err != nil {
			return nil, err
		}
		return s.placed(ctx, sess, streams, rows)
	}, func(e *MineEvent) *MineEvent { return e })
	if err != nil {
		return MineEvents{}, err
	}
	out := MineEvents{Events: newestFirst(lists, func(e MineEvent) int64 { return e.Sequence }), Missing: missing}
	if len(out.Events) > limit {
		out.Events = out.Events[:limit]
		last := out.Events[limit-1].Sequence
		out.NextBefore = &last
	}
	return out, nil
}

// MyAlerts is what is still open since since in every workspace p reads, or in the one workspace
// names, newest first, at most limit of each: a busy workspace does not push out the alerts of another.
func (s *Service) MyAlerts(ctx context.Context, p authn.Principal, enter EnterFunc, workspace string, watched []string, since time.Time, limit int) (MineAlerts, error) {
	lists, missing, err := eachWorkspace(ctx, s, p, enter, workspace, func(ctx context.Context, sess db.Session, streams []domain.Stream) ([]MineAlert, error) {
		rows, err := s.ss.OpenAlerts(ctx, sess, streamIDs(streams), watched, since, int32(limit)+1) //nolint:gosec // bounded by the route
		if err != nil {
			return nil, err
		}
		newest := make([]domain.RecordedEvent, len(rows))
		for i, r := range rows {
			newest[i] = r.Newest
		}
		evs, err := s.placed(ctx, sess, streams, newest)
		if err != nil {
			return nil, err
		}
		out := make([]MineAlert, len(rows))
		for i, r := range rows {
			out[i] = MineAlert{MineEvent: evs[i], Times: r.Times, FirstAt: r.FirstAt, ResolvedSequence: r.ResolvedSequence}
		}
		return out, nil
	}, func(a *MineAlert) *MineEvent { return &a.MineEvent })
	if err != nil {
		return MineAlerts{}, err
	}
	truncated := false
	for i, l := range lists {
		if len(l) > limit {
			lists[i], truncated = l[:limit], true
		}
	}
	return MineAlerts{Alerts: newestFirst(lists, func(a MineAlert) int64 { return a.Sequence }), Truncated: truncated, Missing: missing}, nil
}

// eachWorkspace reads every workspace p reads, or the one named, a few at a time, and returns
// what read answers for each. A stream is read only when the graph says p reads that stream.
//
// A workspace that cannot be read (its database read fails or outlasts MineTimeout) is left out
// and named, and so is one p only belongs to; when none that p reads could be, the read fails.
// An unreachable graph always fails it: what p reads is not known then. No session is held
// across the graph's check.
//
// What a row says is worked out as each workspace is read, and its body dropped: the bodies of
// all workspaces are never held together.
func eachWorkspace[T any](ctx context.Context, s *Service, p authn.Principal, enter EnterFunc, named string,
	read func(ctx context.Context, sess db.Session, streams []domain.Stream) ([]T, error), event func(*T) *MineEvent) ([][]T, []Missing, error) {
	refs := p.AccessibleWorkspaces
	if named != "" {
		refs = []string{named}
	}
	lists, failures := make([][]T, len(refs)), make([]error, len(refs))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(mineAtOnce)
	for i, ref := range refs {
		g.Go(func() (err error) {
			// Nothing above a goroutine recovers: a panic here would end the process.
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("reading the events of workspace %s panicked: %v", ref, r)
				}
			}()
			c, streams, err := s.enterForStreams(gctx, p, enter, ref)
			if err != nil {
				failures[i] = err
				return nil
			}
			readable, err := authz.ReadableOf(gctx, s.d.Graph, c.GraphSubject(), streamIDs(streams))
			if err != nil {
				return err
			}
			streams = slices.DeleteFunc(streams, func(st domain.Stream) bool { return !slices.Contains(readable, st.ID) })
			if len(streams) == 0 {
				return nil
			}
			failures[i] = s.readInTime(gctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
				lists[i], err = read(ctx, sess, streams)
				return err
			})
			entries := map[string]*domain.SourceTypeEntry{}
			for j := range lists[i] {
				e := event(&lists[i][j])
				if err := s.say(gctx, entries, e); err != nil {
					return err
				}
				e.Data = nil
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, nil, err
	}
	// The caller gave up: nothing here says a workspace cannot be read.
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	missing := []Missing{}
	var unreachable *scope.UnreachableError
	var failed error
	for i, err := range failures {
		switch {
		case err == nil:
			continue
		case errors.As(err, &unreachable) && named != "":
			return nil, nil, httpx.HTTPError(http.StatusForbidden, authn.DetailNotAMember)
		case errors.As(err, &unreachable):
			missing = append(missing, Missing{WorkspaceID: refs[i], Reason: MissingNoAccess})
		case named != "":
			return nil, nil, err
		default:
			s.log.ErrorContext(ctx, "A workspace could not be read; left out of its member's events", "workspace_id", refs[i], "user_id", p.UserID, "error", err)
			missing, failed = append(missing, Missing{WorkspaceID: refs[i], Reason: MissingUnavailable}), err
		}
	}
	if failed != nil && len(missing) == len(refs) {
		return nil, nil, failed
	}
	if named == "" {
		for _, id := range p.FolderWorkspaces {
			if !slices.Contains(refs, id) {
				missing = append(missing, Missing{WorkspaceID: id, Reason: MissingNoAccess})
			}
		}
	}
	return lists, missing, nil
}

// enterForStreams is p acting in the workspace ref names, and that workspace's streams.
func (s *Service) enterForStreams(ctx context.Context, p authn.Principal, enter EnterFunc, ref string) (authn.Caller, []domain.Stream, error) {
	entering, cancel := context.WithTimeout(ctx, s.d.MineTimeout)
	defer cancel()
	c, err := enter(entering, p, ref)
	if err != nil {
		return authn.Caller{}, nil, err
	}
	var streams []domain.Stream
	err = s.readInTime(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		if streams, err = s.ss.ListStreams(ctx, sess, nil, StreamListLimit, 0); err != nil {
			return err
		}
		types, err := s.ss.StreamSourceTypes(ctx, sess, streamIDs(streams))
		for i := range streams {
			streams[i].SourceTypes = types[streams[i].ID]
		}
		return err
	})
	return c, streams, err
}

// readInTime is read for at most MineTimeout, waiting for a connection included.
func (s *Service) readInTime(ctx context.Context, ws scope.Workspace, fn func(context.Context, db.Session) error) error {
	ctx, cancel := context.WithTimeout(ctx, s.d.MineTimeout)
	defer cancel()
	return s.read(ctx, ws, func(sess db.Session) error { return fn(ctx, sess) })
}

// placed is evs of the session's workspace with the stream and the source of each. An event that
// was forwarded keeps the source it came by: one of a stream not in streams is not the reader's to see.
func (s *Service) placed(ctx context.Context, sess db.Session, streams []domain.Stream, evs []domain.RecordedEvent) ([]MineEvent, error) {
	var ids []string
	for _, e := range evs {
		if e.SourceID != nil && !slices.Contains(ids, *e.SourceID) {
			ids = append(ids, *e.SourceID)
		}
	}
	sources, err := s.ss.SourcesByIDs(ctx, sess, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]domain.Stream, len(streams))
	for _, st := range streams {
		byID[st.ID] = st
	}
	out := make([]MineEvent, len(evs))
	for i, e := range evs {
		out[i] = MineEvent{RecordedEvent: e, Workspace: sess.Workspace(), Stream: byID[e.StreamID]}
		if e.SourceID != nil {
			if src, ok := sources[*e.SourceID]; ok && byID[src.StreamID].ID != "" {
				out[i].source = &src
			}
		}
	}
	return out, nil
}

// say fills in what a row says of e. It runs outside any session: the catalog, whose entries it
// keeps in entries, opens its own.
func (s *Service) say(ctx context.Context, entries map[string]*domain.SourceTypeEntry, e *MineEvent) error {
	overrides := domain.EventOverrides{}
	if e.source != nil {
		if o, err := domain.ParseEventOverrides(e.source.EventTemplates); err == nil {
			overrides = o
		}
		if e.source.Kind == domain.SourcePoll {
			e.SourceHost = domain.SourceHost(e.source.WebhookConfig)
		}
	}
	var err error
	if e.Summary, err = s.summary(ctx, entries, overrides, e.RecordedEvent); err != nil {
		return err
	}
	e.Line = domain.LineOf(e.Data, e.Summary)
	return nil
}

// summary is one event's line as its source writes it (see summaries).
func (s *Service) summary(ctx context.Context, entries map[string]*domain.SourceTypeEntry, o domain.EventOverrides, e domain.RecordedEvent) (*string, error) {
	if e.SourceType == nil {
		return nil, nil
	}
	if *e.SourceType == domain.PlatformSourceType {
		if body, ok := e.Data["body"].(map[string]any); ok {
			return PlatformEventSummary(body), nil
		}
		return nil, nil
	}
	entry, known := entries[*e.SourceType]
	if !known {
		got, ok, err := s.SourceTypeEntry(ctx, *e.SourceType)
		if err != nil {
			return nil, err
		}
		if ok {
			entry = &got
		}
		entries[*e.SourceType] = entry
	}
	if entry == nil {
		return nil, nil
	}
	return domain.EventSummary(*entry, o, e.Data), nil
}

func streamIDs(streams []domain.Stream) []string {
	out := make([]string, len(streams))
	for i, st := range streams {
		out[i] = st.ID
	}
	return out
}

func newestFirst[T any](lists [][]T, sequence func(T) int64) []T {
	out := slices.Concat(lists...)
	slices.SortFunc(out, func(a, b T) int { return cmp.Compare(sequence(b), sequence(a)) })
	return out
}
