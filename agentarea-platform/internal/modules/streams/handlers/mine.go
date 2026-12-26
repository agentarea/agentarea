package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	gen "github.com/agentarea/agentarea/agentarea-platform/api/openapi/streams"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
)

const (
	// alertsSince is how far back open alerts reach without ?since=.
	alertsSince = 7 * 24 * time.Hour
	// maxWatched is the most streams one request names whose every event is an alert: more ids
	// than that do not fit in an 8 KB request line.
	maxWatched = 100
	// maxWorkspaceRef is the longest workspace id or slug.
	maxWorkspaceRef = 120
)

// mine is the principal of a /v1/me route and the one workspace it is narrowed to, "" for all.
func mine(ctx context.Context, workspace *string) (authn.Principal, string, error) {
	p, ok := authn.PrincipalFrom(ctx)
	if !ok {
		return authn.Principal{}, "", authn.ErrUnauthenticated
	}
	if workspace == nil {
		return p, "", nil
	}
	if len([]rune(*workspace)) > maxWorkspaceRef {
		return authn.Principal{}, "", httpx.Validation(httpx.StringTooLong(maxWorkspaceRef, "query", "workspace"))
	}
	return p, *workspace, nil
}

func (s *Server) ListMyEventsV1MeEventsGet(ctx context.Context, req gen.ListMyEventsV1MeEventsGetRequestObject) (gen.ListMyEventsV1MeEventsGetResponseObject, error) {
	q := req.Params
	p, workspace, err := mine(ctx, q.Workspace)
	if err != nil {
		return nil, err
	}
	f, err := feedFilter(q.StreamId, nil, nil, q.Kind, nil, nil, nil, q.Since, nil, q.Platform)
	if err != nil {
		return nil, err
	}
	before, err := optBound(q.Before, 1, "before")
	if err != nil {
		return nil, err
	}
	limit, err := boundInt(q.Limit, 50, 1, 200, "limit")
	if err != nil {
		return nil, err
	}
	page, err := s.svc.MyEvents(ctx, p, s.enter, workspace, f, before, limit)
	if err != nil {
		return nil, err
	}
	out := gen.MyEventPage{Events: make([]gen.MyEvent, len(page.Events)), Missing: missingOut(page.Missing)}
	for i, e := range page.Events {
		out.Events[i] = gen.MyEvent{WorkspaceId: e.Workspace.ID(), WorkspaceSlug: e.Workspace.Slug(), Stream: myStreamOut(e.Stream), Event: lineOut(e)}
	}
	if page.NextBefore != nil {
		n := int(*page.NextBefore)
		out.NextBefore = &n
	}
	return response{status: http.StatusOK, body: out}, nil
}

func (s *Server) ListMyAlertsV1MeAlertsGet(ctx context.Context, req gen.ListMyAlertsV1MeAlertsGetRequestObject) (gen.ListMyAlertsV1MeAlertsGetResponseObject, error) {
	q := req.Params
	p, workspace, err := mine(ctx, q.Workspace)
	if err != nil {
		return nil, err
	}
	limit, err := boundInt(q.Limit, 200, 1, 500, "limit")
	if err != nil {
		return nil, err
	}
	var watched []string
	if q.WatchedStreamId != nil {
		if len(*q.WatchedStreamId) > maxWatched {
			return nil, httpx.HTTPError(http.StatusUnprocessableEntity, "watched_stream_id names more than 100 streams")
		}
		for _, id := range *q.WatchedStreamId {
			watched = append(watched, id.String())
		}
	}
	since := time.Now().Add(-alertsSince)
	if q.Since != nil {
		since = *q.Since
	}
	list, err := s.svc.MyAlerts(ctx, p, s.enter, workspace, watched, since, limit)
	if err != nil {
		return nil, err
	}
	out := gen.MyAlertList{Alerts: make([]gen.MyAlert, len(list.Alerts)), Truncated: list.Truncated, Missing: missingOut(list.Missing)}
	for i, a := range list.Alerts {
		out.Alerts[i] = gen.MyAlert{WorkspaceId: a.Workspace.ID(), WorkspaceSlug: a.Workspace.Slug(), Stream: myStreamOut(a.Stream), Event: lineOut(a.MineEvent),
			Times: int(a.Times), FirstAt: a.FirstAt.UTC(), LastAt: a.ReceivedAt.UTC(), ResolvedSequence: int(a.ResolvedSequence)}
	}
	return response{status: http.StatusOK, body: out}, nil
}

func missingOut(ms []service.Missing) []gen.MissingWorkspace {
	out := make([]gen.MissingWorkspace, len(ms))
	for i, m := range ms {
		out[i] = gen.MissingWorkspace{WorkspaceId: m.WorkspaceID, Reason: gen.MissingWorkspaceReason(m.Reason)}
	}
	return out
}

func myStreamOut(st domain.Stream) gen.MyEventStream {
	types := st.SourceTypes
	if types == nil {
		types = []string{}
	}
	return gen.MyEventStream{Id: uuid.MustParse(st.ID), Name: st.Name, Kind: st.Kind, SourceTypes: types}
}

func lineOut(e service.MineEvent) gen.MyEventLine {
	out := gen.MyEventLine{Sequence: int(e.Sequence), EventId: uuid.MustParse(e.ID), StreamId: uuid.MustParse(e.StreamID), SourceType: e.SourceType,
		Kind: e.Kind, SessionKey: e.SessionKey, Sender: e.Sender, Summary: e.Summary, ReceivedAt: e.ReceivedAt.UTC(), OccurredAt: e.OccurredAt.UTC(),
		Attachments: len(e.Attachments), Title: e.Line.Title, Text: e.Line.Text, SenderName: e.Line.Sender}
	if e.SourceID != nil {
		id := uuid.MustParse(*e.SourceID)
		out.SourceId = &id
	}
	if e.SourceHost != "" {
		out.SourceHost = &e.SourceHost
	}
	return out
}

func (x response) VisitListMyEventsV1MeEventsGetResponse(w http.ResponseWriter) error {
	return x.write(w)
}

func (x response) VisitListMyAlertsV1MeAlertsGetResponse(w http.ResponseWriter) error {
	return x.write(w)
}
