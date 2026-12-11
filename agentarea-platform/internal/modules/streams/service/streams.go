package service

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

// StreamListLimit is the most streams a stream-name lookup reads (list_streams(limit=1000)).
const StreamListLimit = 1000

func parseStreamID(id string) (uuid.UUID, error) {
	u, err := uuid.Parse(id)
	if err != nil {
		return uuid.UUID{}, domain.StreamNotFound(id)
	}
	return u, nil
}

// visibleStreams is the workspace's streams the caller may read, at most StreamListLimit: the
// rows the store selects, checked with authz.ReadableOf. It never enumerates the graph (ADR-0070).
func (s *Service) visibleStreams(ctx context.Context, sess db.Session, c authn.Caller) ([]domain.Stream, error) {
	rows, err := s.ss.ListStreams(ctx, sess, nil, StreamListLimit, 0)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	readable, err := authz.ReadableOf(ctx, s.d.Graph, c.GraphSubject(), ids)
	if err != nil {
		return nil, err
	}
	keep := make(map[string]bool, len(readable))
	for _, id := range readable {
		keep[id] = true
	}
	return slices.DeleteFunc(rows, func(r domain.Stream) bool { return !keep[r.ID] }), nil
}

// RequireStream is the route's requires(permission, "stream", stream_id).
func (s *Service) RequireStream(ctx context.Context, permission, streamID string) error {
	c, err := callerOf(ctx)
	if err != nil {
		return err
	}
	return s.perms.Require(ctx, c, permission, "stream", streamID)
}

// ListStreams is list_streams narrowed to the streams the caller may read.
func (s *Service) ListStreams(ctx context.Context, limit, offset int) ([]domain.Stream, error) {
	c, err := callerOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.Stream
	err = s.read(ctx, c.Workspace, func(sess db.Session) error {
		visible, err := s.visibleStreams(ctx, sess, c)
		if err != nil {
			return err
		}
		out = visible[min(offset, len(visible)):min(offset+limit, len(visible))]
		return nil
	})
	return out, err
}

// CreateStream is create_stream: the platform stream's name is refused; the creator owns the stream.
func (s *Service) CreateStream(ctx context.Context, name, description string) (domain.Stream, error) {
	c, err := callerOf(ctx)
	if err != nil {
		return domain.Stream{}, err
	}
	if name == domain.PlatformStreamName {
		return domain.Stream{}, domain.Fail(domain.ErrNameTaken,
			fmt.Sprintf("%s is the name of the workspace's platform stream", domain.PyRepr(name)))
	}
	var out domain.Stream
	err = s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		out, err = s.ss.InsertStream(ctx, sess, domain.Stream{
			ID: uuid.NewString(), Name: name, Description: description, Kind: domain.StreamCustom, CreatedBy: c.UserID,
		}, s.now())
		return err
	})
	if err != nil {
		return domain.Stream{}, err
	}
	if err := authz.GrantResourceOwner(ctx, s.d.Graph, out.ID, c.Workspace.ID(), authz.UserSubject(c.UserID), authz.OwnerRelations()); err != nil {
		return domain.Stream{}, err
	}
	return out, nil
}

// GetStream is get_stream.
func (s *Service) GetStream(ctx context.Context, id string) (domain.Stream, error) {
	c, err := callerOf(ctx)
	if err != nil {
		return domain.Stream{}, err
	}
	var out domain.Stream
	err = s.read(ctx, c.Workspace, func(sess db.Session) error {
		out, err = s.getStream(ctx, sess, id)
		return err
	})
	return out, err
}

// WithSourceTypes fills each stream's SourceTypes, which the stream list and read show; one query
// for all of them, kept off the paths that read a stream to handle an event.
func (s *Service) WithSourceTypes(ctx context.Context, streams []domain.Stream) error {
	c, err := callerOf(ctx)
	if err != nil {
		return err
	}
	ids := make([]string, len(streams))
	for i, st := range streams {
		ids[i] = st.ID
	}
	return s.read(ctx, c.Workspace, func(sess db.Session) error {
		types, err := s.ss.StreamSourceTypes(ctx, sess, ids)
		for i := range streams {
			streams[i].SourceTypes = types[streams[i].ID]
		}
		return err
	})
}

// WithLastEvents fills each stream's newest event and its one line, as the feed writes it.
func (s *Service) WithLastEvents(ctx context.Context, streams []domain.Stream) error {
	c, err := callerOf(ctx)
	if err != nil {
		return err
	}
	ids := make([]string, len(streams))
	for i, st := range streams {
		ids[i] = st.ID
	}
	return s.read(ctx, c.Workspace, func(sess db.Session) error {
		latest, err := s.ss.LatestEvents(ctx, sess, ids)
		if err != nil {
			return err
		}
		evs := make([]domain.RecordedEvent, 0, len(latest))
		for _, e := range latest {
			evs = append(evs, e)
		}
		summaries, err := s.summaries(ctx, sess, evs)
		if err != nil {
			return err
		}
		for i := range streams {
			if e, ok := latest[streams[i].ID]; ok {
				streams[i].LastEvent = &domain.LastEvent{ReceivedAt: e.ReceivedAt, Summary: summaries[e.ID]}
			}
		}
		return nil
	})
}

func (s *Service) getStream(ctx context.Context, sess db.Session, id string) (domain.Stream, error) {
	u, err := parseStreamID(id)
	if err != nil {
		return domain.Stream{}, err
	}
	st, ok, err := s.ss.GetStream(ctx, sess, u)
	if err != nil {
		return domain.Stream{}, err
	}
	if !ok {
		return domain.Stream{}, domain.StreamNotFound(id)
	}
	return st, nil
}

// ensureDeletable is ensure_deletable: the stream row stays locked until commit.
func (s *Service) ensureDeletable(ctx context.Context, sess db.Session, id uuid.UUID) error {
	st, ok, err := s.ss.LockForDelete(ctx, sess, id)
	if err != nil {
		return err
	}
	if !ok {
		return domain.StreamNotFound(id.String())
	}
	if st.Kind == domain.StreamPlatform {
		return domain.Fail(domain.ErrManagedByPlatform,
			fmt.Sprintf("Stream %s is the workspace's platform stream and cannot be deleted", id))
	}
	triggers, err := s.ss.TriggerIDsOnStream(ctx, sess, id)
	if err != nil {
		return err
	}
	writers, err := s.ss.WritersInto(ctx, sess, id)
	if err != nil {
		return err
	}
	if len(triggers) == 0 && len(writers) == 0 {
		return nil
	}
	var forwards, processors [][2]string
	for _, w := range writers {
		switch w.Kind {
		case domain.SubForward:
			forwards = append(forwards, [2]string{w.ID, w.StreamID})
		case domain.SubProcessor:
			processors = append(processors, [2]string{w.ID, w.StreamID})
		}
	}
	return domain.InUse(id.String(), triggers, forwards, processors)
}

// DeleteStream is delete_stream_with_sources: refused while a trigger subscribes to it or a
// forward or processor writes into it; its sources' credentials and its external subscribers'
// secrets go with it.
func (s *Service) DeleteStream(ctx context.Context, id string) error {
	c, err := callerOf(ctx)
	if err != nil {
		return err
	}
	u, err := parseStreamID(id)
	if err != nil {
		return err
	}
	return s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		if err := s.ensureDeletable(ctx, sess, u); err != nil {
			return err
		}
		sources, err := s.ss.ListSources(ctx, sess, u)
		if err != nil {
			return err
		}
		for _, src := range sources {
			if err := s.releaseSource(ctx, sess, c, src); err != nil {
				return err
			}
		}
		external, err := s.ss.ExternalOnStream(ctx, sess, u)
		if err != nil {
			return err
		}
		if err := s.releaseSubscriberSecrets(ctx, sess, c, external); err != nil {
			return err
		}
		ok, err := s.ss.DeleteStream(ctx, sess, u)
		if err != nil {
			return err
		}
		if !ok {
			return domain.StreamNotFound(id)
		}
		return subscriptionsChanged(ctx, sess, c.UserID, u.String())
	})
}
