package service

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

// ErrNotConnectionOwner is set_sharing's refusal (403).
var ErrNotConnectionOwner = &domain.Forbidden{Msg: "Only whoever added this connection can change who may use it."}

// ErrNotCredentialOwner refuses a change to where a personal connection's
// credential is sent or what it carries (403).
var ErrNotCredentialOwner = &domain.Forbidden{Msg: "Only this connection's owner can change where its credential is sent."}

// ErrNotCredentialUser refuses a request sent with a personal connection's
// credential by someone it was not lent to (403).
var ErrNotCredentialUser = &domain.Forbidden{Msg: "Only this connection's owner, or someone it was lent to, can send requests with its credential."}

// RequireCredentialUse is the check of a route that sends a connection's
// credential: on a personal connection the caller must hold use_connection.
func (s *Service) RequireCredentialUse(ctx context.Context, c authn.Caller, resourceType, id string) error {
	personal, err := s.isPersonal(ctx, id)
	if err != nil || !personal {
		return err
	}
	ok, err := s.perms.Check(ctx, c.GraphSubject(), "use_connection", resourceType, id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotCredentialUser
	}
	return nil
}

// requireCredentialOwner lets only whoever added a personal connection change
// where its credential is sent; a workspace connection's credential is the
// workspace's, so the route's edit is enough.
func (s *Service) requireCredentialOwner(ctx context.Context, c authn.Caller, id string) error {
	personal, err := s.isPersonal(ctx, id)
	if err != nil || !personal {
		return err
	}
	owner, err := authz.IsConnectionOwner(ctx, s.d.Graph, c.GraphSubject(), id)
	if err != nil {
		return err
	}
	if !owner {
		return ErrNotCredentialOwner
	}
	return nil
}

func (s *Service) isPersonal(ctx context.Context, id string) (bool, error) {
	personal, err := authz.PersonalConnectionIDs(ctx, s.d.Graph, []string{id})
	if err != nil {
		return false, err
	}
	_, ok := personal[id]
	return ok, nil
}

// ErrNotAMember refuses to lend a connection to someone outside its workspace (404).
var ErrNotAMember = &domain.NotFound{Msg: "This person is not a member of the workspace."}

// People are the members a connection is lent to besides its owner, who alone
// may see and change them.
func (s *Service) People(ctx context.Context, c authn.Caller, id string) ([]string, error) {
	if err := s.requireOwner(ctx, c, id); err != nil {
		return nil, err
	}
	return authz.ConnectionPeople(ctx, s.d.Graph, id)
}

// SetPerson lends a connection to a member of its workspace or takes it back.
// The loan decides only while the connection is personal: one shared with the
// workspace is every member's.
func (s *Service) SetPerson(ctx context.Context, c authn.Caller, id, userID string, lent bool) error {
	if err := s.requireOwner(ctx, c, id); err != nil {
		return err
	}
	w, err := s.graphWriter()
	if err != nil {
		return err
	}
	loan := authz.PersonLoan(id, userID)
	if !lent {
		_, err := authz.DeleteIdempotent(ctx, w, loan)
		return err
	}
	member, err := authz.IsWorkspaceMember(ctx, s.d.Graph, c.Workspace.ID(), userID)
	if err != nil {
		return err
	}
	if !member {
		return ErrNotAMember
	}
	_, err = authz.WriteIdempotent(ctx, w, loan)
	return err
}

func (s *Service) requireOwner(ctx context.Context, c authn.Caller, id string) error {
	owner, err := authz.IsConnectionOwner(ctx, s.d.Graph, c.GraphSubject(), id)
	if err != nil {
		return err
	}
	if !owner {
		return ErrNotConnectionOwner
	}
	return nil
}

// SharingOf is sharing_of: personal from the graph, owned when the caller added it.
func (s *Service) SharingOf(ctx context.Context, c authn.Caller, ids []string, createdBy map[string]string) (map[string]domain.Sharing, error) {
	personal, err := authz.PersonalConnectionIDs(ctx, s.d.Graph, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]domain.Sharing, len(ids))
	for _, id := range ids {
		_, p := personal[id]
		out[id] = domain.Sharing{Personal: p, IsOwner: createdBy[id] == c.UserID}
	}
	return out, nil
}

// SetSharing is set_sharing: only the connection's owner may share it with the
// workspace or take it back; making it personal first lends it to every agent
// whose saved tools name it.
func (s *Service) SetSharing(ctx context.Context, c authn.Caller, id string, shared bool) error {
	if err := s.requireOwner(ctx, c, id); err != nil {
		return err
	}
	w, ok := s.d.Graph.(authz.Writer)
	if !ok {
		return errNoGraphWriter
	}
	if shared {
		return authz.ShareWithWorkspace(ctx, w, id)
	}
	if s.d.Agents == nil {
		return errNoAgents
	}
	agents, err := s.d.Agents.Naming(ctx, c.Workspace, id)
	if err != nil {
		return err
	}
	for _, agentID := range agents {
		if err := authz.LendConnection(ctx, w, id, agentID); err != nil {
			return err
		}
	}
	return authz.MakePersonal(ctx, w, id)
}
