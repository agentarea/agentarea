// Package service of dataplanes: managing a workspace's own machines, the
// join that admits one, and which of them a connection may name (ADR-0075,
// ADR-0077).
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	ksecrets "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/secrets"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// Store is the dataplanes repository (store.Store).
type Store interface {
	InsertJoinToken(ctx context.Context, s db.Session, t domain.JoinToken, hash string) error
	ListJoinTokens(ctx context.Context, s db.Session) ([]domain.JoinToken, error)
	RevokeJoinToken(ctx context.Context, s db.Session, id string, now time.Time) (bool, error)
	JoinTokenByHash(ctx context.Context, q db.Querier, hash string) (domain.JoinToken, bool, error)
	UseJoinToken(ctx context.Context, s db.Session, id string) (bool, error)
	LockJoins(ctx context.Context, s db.Session) error
	LiveDataplanes(ctx context.Context, s db.Session, ownerID string, now time.Time) (int, error)
	InsertDataplane(ctx context.Context, s db.Session, d domain.Dataplane, keyHash, keyPrefix string) error
	ListDataplanes(ctx context.Context, s db.Session) ([]domain.Dataplane, error)
	Dataplane(ctx context.Context, s db.Session, id string) (domain.Dataplane, bool, error)
	LockedDataplane(ctx context.Context, s db.Session, id string) (domain.Dataplane, bool, error)
	Named(ctx context.Context, s db.Session, name string) ([]string, error)
	DataplaneByKeyHash(ctx context.Context, q db.Querier, hash string) (domain.Dataplane, bool, error)
	RevokeDataplane(ctx context.Context, s db.Session, id string, now time.Time) (bool, error)
	Seen(ctx context.Context, s db.Session, id string, h domain.Hello, now time.Time) (bool, error)
	Touch(ctx context.Context, s db.Session, id string, c *api.Capacity, now time.Time) (bool, error)
	InsertRegistryCredential(ctx context.Context, s db.Session, c domain.RegistryCredential) error
	ListRegistryCredentials(ctx context.Context, s db.Session) ([]domain.RegistryCredential, error)
	RegistryCredentialFor(ctx context.Context, s db.Session, registry string) (domain.RegistryCredential, bool, error)
	DeleteRegistryCredential(ctx context.Context, s db.Session, id string) (bool, error)
}

// SecretUse is the workspace's secret catalog bound to the caller: whether
// it may wire a secret in, and the references that keep the secret from
// being deleted while a credential names it.
type SecretUse interface {
	GetForUse(ctx context.Context, id string) (ksecrets.Secret, error)
	StageReferences(ctx context.Context, s db.Session, consumerType, consumerID string, refs []ksecrets.Reference) error
}

// Links are the machines' sockets, in any process (tunnel.Registry).
type Links interface {
	Connected(ctx context.Context, ids []string) (map[string]bool, error)
	Disconnect(ctx context.Context, id string) error
}

// Graph is what the service asks and writes of the authorization graph.
type Graph interface {
	authz.Checker
	authz.BatchChecker
	authz.Writer
}

// Deps are the service's ports.
type Deps struct {
	DB    db.Database
	Store Store
	Graph Graph
	Links Links
	// Clients unbinds the harness clients of a machine its workspace revokes (agents).
	Clients agentsapi.MachineClients
	// Turns fails the turns those clients have in progress (runs).
	Turns runsapi.ClientTurns
	// MaxMachines caps a workspace's live machines.
	MaxMachines int
	// Off: the deployment has no data planes; no join token is created and
	// no connection names a machine.
	Off bool
	// Only are the ids of the workspaces that may have data planes; empty:
	// every workspace may.
	Only []string
	// Reconnect is how long after it was last seen alive a machine without a
	// socket may still come back before it is lost.
	Reconnect time.Duration
	// CapacityFresh is how old a machine's capacity report may be for
	// placement to go by it.
	CapacityFresh time.Duration
	// Secrets binds the workspace's secret catalog to a caller; nil refuses
	// registry credential writes.
	Secrets func(ws scope.Workspace, actor ksecrets.Actor) SecretUse
	// SecretValue reads a workspace secret's value at the moment of use.
	SecretValue func(ctx context.Context, workspaceID, secretID string) (string, error)
	Now         func() time.Time
	Log         *slog.Logger
}

// Service is dataplanes' behaviour.
type Service struct{ d Deps }

var (
	_ api.Machines   = (*Service)(nil)
	_ api.Choices    = (*Service)(nil)
	_ api.Identities = (*Service)(nil)
)

// New builds the service.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Service{d: d}
}

// off is why a workspace may have no data planes; nil when it may.
func (s *Service) off(workspaceID string) error {
	switch {
	case s.d.Off:
		return domain.ErrOff
	case len(s.d.Only) > 0 && !slices.Contains(s.d.Only, workspaceID):
		return domain.ErrOffHere
	}
	return nil
}

// Machine is a data plane as its managers see it.
type Machine struct {
	domain.Dataplane
	Connected bool
}

// workspaceSubject is the graph's name of a workspace as the user of a tuple.
func workspaceSubject(workspaceID string) string {
	return authz.ObjectRef(authz.TypeWorkspace, workspaceID)
}

// boundTuple binds a machine to its one workspace.
func boundTuple(workspaceID, machineID string) authz.Tuple {
	return authz.Tuple{User: workspaceSubject(workspaceID), Relation: authz.RelWorkspace, Object: authz.ObjectRef(authz.TypeDataplane, machineID)}
}

// requireManage refuses a caller the graph does not let manage the
// workspace's data planes.
func (s *Service) requireManage(ctx context.Context, c authn.Caller) error {
	ok, err := s.d.Graph.Check(ctx, c.GraphSubject(), authz.DataplanesManage, authz.TypeWorkspace, c.Workspace.ID())
	if err != nil {
		return err
	}
	if !ok {
		s.d.Log.WarnContext(ctx, "data plane management denied", "subject", c.GraphSubject(), "workspace_id", c.Workspace.ID())
		return authz.ErrDenied
	}
	return nil
}

// requireJoinPersonal refuses a caller who may not have a machine of their own here: one the
// graph does not let, an agent, or the model speaking through a turn's token.
func (s *Service) requireJoinPersonal(ctx context.Context, c authn.Caller) error {
	if c.ActsAsAgent() || (c.Credential != nil && c.Credential.Kind == authn.KindTurn) {
		return authz.ErrDenied
	}
	ok, err := s.d.Graph.Check(ctx, c.GraphSubject(), authz.DataplanesJoinPersonal, authz.TypeWorkspace, c.Workspace.ID())
	if err != nil {
		return err
	}
	if !ok {
		s.d.Log.WarnContext(ctx, "joining a personal machine denied", "subject", c.GraphSubject(), "workspace_id", c.Workspace.ID())
		return authz.ErrDenied
	}
	return nil
}

// machineTuples are what the graph holds of a machine: its workspace, and whose own it is.
func machineTuples(d domain.Dataplane) []authz.Tuple {
	out := []authz.Tuple{boundTuple(d.WorkspaceID, d.ID)}
	if d.OwnerID != "" {
		obj := authz.ObjectRef(authz.TypeDataplane, d.ID)
		out = append(out, authz.Tuple{User: authz.EveryUser, Relation: authz.RelPersonal, Object: obj},
			authz.Tuple{User: authz.EveryAgent, Relation: authz.RelPersonal, Object: obj},
			authz.Tuple{User: authz.UserSubject(d.OwnerID), Relation: authz.RelOwner, Object: obj})
	}
	return out
}

// CreateJoinToken issues a join token; its secret is returned once.
func (s *Service) CreateJoinToken(ctx context.Context, c authn.Caller, req domain.NewJoinToken) (domain.JoinToken, string, error) {
	kind := domain.JoinTokenKind
	if req.Personal {
		kind = domain.PersonalJoinTokenKind
		if err := s.requireJoinPersonal(ctx, c); err != nil {
			return domain.JoinToken{}, "", err
		}
	} else if err := s.requireManage(ctx, c); err != nil {
		return domain.JoinToken{}, "", err
	}
	if err := s.off(c.Workspace.ID()); err != nil {
		return domain.JoinToken{}, "", err
	}
	name := strings.TrimSpace(req.Name)
	now := s.d.Now().UTC()
	switch {
	case name == "" || len(name) > 255:
		return domain.JoinToken{}, "", &domain.InvalidError{Msg: "a join token needs a name of at most 255 characters"}
	case req.ExpiresAt != nil && !req.ExpiresAt.After(now):
		return domain.JoinToken{}, "", &domain.InvalidError{Msg: "a join token's expiry must be in the future"}
	case req.MaxUses != nil && *req.MaxUses < 1:
		return domain.JoinToken{}, "", &domain.InvalidError{Msg: "a join token admits at least one machine"}
	}
	if req.Personal {
		if req.MaxUses != nil && *req.MaxUses != 1 {
			return domain.JoinToken{}, "", &domain.InvalidError{Msg: "a personal join token admits one machine"}
		}
		one, last := 1, now.Add(domain.PersonalJoinWithin)
		req.MaxUses = &one
		if req.ExpiresAt == nil || req.ExpiresAt.After(last) {
			req.ExpiresAt = &last
		}
	}
	secret, prefix, hash, err := domain.NewSecret(kind)
	if err != nil {
		return domain.JoinToken{}, "", err
	}
	t := domain.JoinToken{ID: uuid.NewString(), WorkspaceID: c.Workspace.ID(), Name: name, Prefix: prefix,
		CreatedBy: c.UserID, CreatedAt: now, ExpiresAt: req.ExpiresAt, MaxUses: req.MaxUses, Personal: req.Personal}
	if err := s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, ss db.Session) error {
		return s.d.Store.InsertJoinToken(ctx, ss, t, hash)
	}); err != nil {
		return domain.JoinToken{}, "", fmt.Errorf("store join token: %w", err)
	}
	return t, secret, nil
}

// ListJoinTokens is the workspace's join tokens, revoked ones too.
func (s *Service) ListJoinTokens(ctx context.Context, c authn.Caller) ([]domain.JoinToken, error) {
	if err := s.requireManage(ctx, c); err != nil {
		return nil, err
	}
	ss, done, err := s.d.DB.Read(ctx, c.Workspace)
	if err != nil {
		return nil, err
	}
	defer done()
	return s.d.Store.ListJoinTokens(ctx, ss)
}

// RevokeJoinToken stops a join token admitting machines; those it admitted stay.
func (s *Service) RevokeJoinToken(ctx context.Context, c authn.Caller, id string) error {
	if err := s.requireManage(ctx, c); err != nil {
		return err
	}
	return s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, ss db.Session) error {
		ok, err := s.d.Store.RevokeJoinToken(ctx, ss, id, s.d.Now().UTC())
		if err == nil && !ok {
			return domain.ErrJoinTokenNotFound
		}
		return err
	})
}

// ListDataplanes is the workspace's machines the caller may manage, each
// checked on its own (ADR-0070), with whether its socket lives.
func (s *Service) ListDataplanes(ctx context.Context, c authn.Caller) ([]Machine, error) {
	// A member who manages none of the workspace's machines lists their own.
	if err := s.requireManage(ctx, c); errors.Is(err, authz.ErrDenied) {
		if err := s.requireJoinPersonal(ctx, c); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	all, err := s.dataplanes(ctx, c.Workspace)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(all))
	for i, d := range all {
		ids[i] = d.ID
	}
	allowed, err := authz.AllowedOf(ctx, s.d.Graph, c.GraphSubject(), authz.CanManage, authz.TypeDataplane, ids)
	if err != nil {
		return nil, err
	}
	connected, err := s.d.Links.Connected(ctx, allowed)
	if err != nil {
		return nil, fmt.Errorf("read data plane connections: %w", err)
	}
	out := make([]Machine, 0, len(allowed))
	for _, d := range all {
		if slices.Contains(allowed, d.ID) {
			out = append(out, Machine{Dataplane: d, Connected: d.RevokedAt == nil && connected[d.ID]})
		}
	}
	return out, nil
}

func (s *Service) dataplanes(ctx context.Context, ws scope.Workspace) ([]domain.Dataplane, error) {
	ss, done, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return nil, err
	}
	defer done()
	return s.d.Store.ListDataplanes(ctx, ss)
}

// RevokeDataplane revokes a machine: its key opens no socket again, the graph
// no longer binds it to the workspace, and its socket is dropped.
func (s *Service) RevokeDataplane(ctx context.Context, c authn.Caller, id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return domain.ErrDataplaneNotFound
	}
	ok, err := s.d.Graph.Check(ctx, c.GraphSubject(), authz.CanManage, authz.TypeDataplane, id)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrDataplaneNotFound
	}
	if s.d.Clients == nil || s.d.Turns == nil {
		return errors.New("revoking a data plane needs the clients it unbinds (agents) and their turns (runs)")
	}
	var unbound []string
	var machine domain.Dataplane
	if err := s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, ss db.Session) error {
		var ok bool
		var err error
		if machine, ok, err = s.d.Store.Dataplane(ctx, ss, id); err != nil {
			return err
		} else if !ok {
			return domain.ErrDataplaneNotFound
		}
		found, err := s.d.Store.RevokeDataplane(ctx, ss, id, s.d.Now().UTC())
		if err == nil && !found {
			return domain.ErrDataplaneNotFound
		}
		if err != nil {
			return err
		}
		unbound, err = s.d.Clients.UnbindMachine(ctx, ss, id)
		return err
	}); err != nil {
		return err
	}
	// The machine is revoked for good now, so a retry finds nothing: do all of it, whatever fails.
	var failed error
	if err := s.d.Links.Disconnect(ctx, id); err != nil {
		failed = fmt.Errorf("drop the socket of data plane %s: %w", id, err)
	}
	// The workspace goes first and whose machine it was last: at no point is it anyone else's.
	for _, t := range machineTuples(machine) {
		if _, err := authz.DeleteIdempotent(ctx, s.d.Graph, t); err != nil {
			failed = errors.Join(failed, fmt.Errorf("unbind data plane %s from its workspace: %w", id, err))
		}
	}
	for _, client := range unbound {
		if err := s.d.Turns.StopClientTurns(ctx, c.Workspace, client, "The machine this client's turns ran on was revoked."); err != nil {
			failed = errors.Join(failed, fmt.Errorf("stop the turns of client %s on revoked data plane %s: %w", client, id, err))
		}
	}
	if failed != nil {
		return failed
	}
	s.d.Log.InfoContext(ctx, "data plane revoked", "dataplane_id", id, "workspace_id", c.Workspace.ID(), "by", c.UserID)
	return nil
}

// Join trades a join token for a new machine's own key. Any token that does
// not admit is domain.ErrJoinRefused, whatever the reason.
func (s *Service) Join(ctx context.Context, req domain.JoinRequest) (domain.Joined, error) {
	if !domain.IsSecret(req.Token, domain.JoinTokenKind) && !domain.IsSecret(req.Token, domain.PersonalJoinTokenKind) {
		return domain.Joined{}, domain.ErrJoinRefused
	}
	if err := validMachine(req.Name); err != nil {
		return domain.Joined{}, err
	}
	t, err := s.joinToken(ctx, domain.HashSecret(req.Token))
	if err != nil {
		return domain.Joined{}, err
	}
	now := s.d.Now().UTC()
	if err := t.Usable(now); err != nil {
		s.d.Log.WarnContext(ctx, "data plane join refused", "join_token_id", t.ID, "workspace_id", t.WorkspaceID, "reason", err.Error())
		return domain.Joined{}, domain.ErrJoinRefused
	}
	if err := s.off(t.WorkspaceID); err != nil {
		s.d.Log.WarnContext(ctx, "data plane join refused", "join_token_id", t.ID, "workspace_id", t.WorkspaceID, "reason", err.Error())
		return domain.Joined{}, domain.ErrJoinRefused
	}
	ws, err := scope.NewWorkspace(t.WorkspaceID, "")
	if err != nil {
		return domain.Joined{}, err
	}
	kind := domain.KeyKind
	if t.Personal {
		kind = domain.PersonalKeyKind
	}
	key, keyPrefix, keyHash, err := domain.NewSecret(kind)
	if err != nil {
		return domain.Joined{}, err
	}
	d := domain.Dataplane{ID: uuid.NewString(), WorkspaceID: t.WorkspaceID, JoinTokenID: t.ID, Name: strings.TrimSpace(req.Name),
		Version: req.Version, Backend: req.Backend, CreatedAt: now}
	limit := s.d.MaxMachines
	if t.Personal {
		d.OwnerID, limit = t.CreatedBy, domain.MaxPersonalMachines
	}
	if err := s.d.DB.Write(ctx, ws, func(ctx context.Context, ss db.Session) error {
		if err := s.d.Store.LockJoins(ctx, ss); err != nil {
			return err
		}
		used, err := s.d.Store.UseJoinToken(ctx, ss, t.ID)
		if err != nil {
			return err
		}
		if !used {
			s.d.Log.WarnContext(ctx, "data plane join refused", "join_token_id", t.ID, "workspace_id", t.WorkspaceID, "reason", "revoked or used up")
			return domain.ErrJoinRefused
		}
		live, err := s.d.Store.LiveDataplanes(ctx, ss, d.OwnerID, now)
		if err != nil {
			return err
		}
		if live >= limit {
			s.d.Log.WarnContext(ctx, "data plane join refused", "join_token_id", t.ID, "workspace_id", t.WorkspaceID, "reason", "machine cap", "cap", limit)
			return domain.ErrMachineLimit
		}
		if err := s.d.Store.InsertDataplane(ctx, ss, d, keyHash, keyPrefix); err != nil {
			return err
		}
		// The binding is written before the row commits: a machine the graph
		// does not bind is never stored.
		// Whose machine it is goes first: bound to the workspace alone it would be any admin's.
		tuples := machineTuples(d)
		slices.Reverse(tuples)
		for _, t := range tuples {
			if _, err := authz.WriteIdempotent(ctx, s.d.Graph, t); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return domain.Joined{}, fmt.Errorf("register data plane: %w", err)
	}
	s.d.Log.InfoContext(ctx, "data plane joined", "dataplane_id", d.ID, "workspace_id", d.WorkspaceID, "join_token_id", t.ID, "name", d.Name)
	return domain.Joined{ID: d.ID, WorkspaceID: d.WorkspaceID, Key: key}, nil
}

func validMachine(name string) error {
	if n := strings.TrimSpace(name); n == "" || len(n) > 255 {
		return &domain.InvalidError{Msg: "a data plane needs a name of at most 255 characters"}
	}
	return nil
}

func (s *Service) joinToken(ctx context.Context, hash string) (domain.JoinToken, error) {
	q, done, err := s.d.DB.Global().Read(ctx)
	if err != nil {
		return domain.JoinToken{}, err
	}
	defer done()
	t, ok, err := s.d.Store.JoinTokenByHash(ctx, q, hash)
	if err != nil {
		return domain.JoinToken{}, err
	}
	if !ok {
		return domain.JoinToken{}, domain.ErrJoinRefused
	}
	return t, nil
}

// Authenticate finds the live machine a key belongs to: domain.ErrRevoked for
// a revoked machine's key, domain.ErrKeyRefused for any other that opens no
// socket.
func (s *Service) Authenticate(ctx context.Context, key string) (domain.Dataplane, error) {
	if !domain.IsKey(key) {
		return domain.Dataplane{}, domain.ErrKeyRefused
	}
	q, done, err := s.d.DB.Global().Read(ctx)
	if err != nil {
		return domain.Dataplane{}, err
	}
	defer done()
	d, ok, err := s.d.Store.DataplaneByKeyHash(ctx, q, domain.HashSecret(key))
	if err != nil {
		return domain.Dataplane{}, err
	}
	if !ok {
		return domain.Dataplane{}, domain.ErrKeyRefused
	}
	if d.RevokedAt != nil {
		return domain.Dataplane{}, domain.ErrRevoked
	}
	return d, nil
}

// personalHello refuses a machine that does not know whose it is: a personal one runs its
// owner's turns and nothing of the workspace, and only there may a CLI without a command
// jail run on the ground that its turns are its owner's.
func personalHello(d domain.Dataplane, h domain.Hello) error {
	switch personal := d.OwnerID != ""; {
	case personal != h.Personal:
		return &domain.InvalidError{Msg: "the machine joined as personal or as the workspace's and now says otherwise; start it as it joined"}
	case personal && slices.Contains(h.RolesOrMCP(), api.RoleMCP):
		return &domain.InvalidError{Msg: "a personal machine runs its owner's harness turns only, no MCP servers"}
	}
	return nil
}

// Hello records what an authenticated machine said when its socket opened.
func (s *Service) Hello(ctx context.Context, d domain.Dataplane, h domain.Hello) error {
	ws, err := scope.NewWorkspace(d.WorkspaceID, "")
	if err != nil {
		return err
	}
	if h.Capacity != nil && !h.Capacity.Sane() {
		s.d.Log.WarnContext(ctx, "a data plane's hello reports an impossible capacity; keeping none", "dataplane_id", d.ID, "capacity", *h.Capacity)
		h.Capacity = nil
	}
	if err := personalHello(d, h); err != nil {
		return err
	}
	return s.d.DB.Write(ctx, ws, func(ctx context.Context, ss db.Session) error {
		ok, err := s.d.Store.Seen(ctx, ss, d.ID, h, s.d.Now().UTC())
		if err == nil && !ok {
			return domain.ErrKeyRefused
		}
		return err
	})
}

// Alive records that a machine's socket still lives, with the capacity it
// reports now (nil keeps the last); domain.ErrRevoked once it is revoked,
// which closes the socket as revoked.
func (s *Service) Alive(ctx context.Context, workspaceID, machineID string, c *api.Capacity) error {
	ws, err := scope.NewWorkspace(workspaceID, "")
	if err != nil {
		return err
	}
	return s.d.DB.Write(ctx, ws, func(ctx context.Context, ss db.Session) error {
		ok, err := s.d.Store.Touch(ctx, ss, machineID, c, s.d.Now().UTC())
		if err == nil && !ok {
			return fmt.Errorf("%w: %s", domain.ErrRevoked, machineID)
		}
		return err
	})
}

// Choose is nil when c may name machineID for a workload of its workspace
// (ADR-0077): the graph lets c have work run on the machine, and it is the
// workspace's and not revoked. Placement asks the graph again on every start.
func (s *Service) Choose(ctx context.Context, c authn.Caller, machineID string) error {
	if err := s.off(c.Workspace.ID()); err != nil {
		return fmt.Errorf("%w: %w", api.ErrNotChoosable, err)
	}
	if _, err := uuid.Parse(machineID); err != nil {
		return fmt.Errorf("%w: %q is not a machine id", api.ErrNotChoosable, machineID)
	}
	ok, err := s.d.Graph.Check(ctx, c.GraphSubject(), authz.CanRun, authz.TypeDataplane, machineID)
	if err != nil {
		return err
	}
	if !ok {
		s.d.Log.WarnContext(ctx, "a connection may not name a data plane the caller may not manage",
			"subject", c.GraphSubject(), "workspace_id", c.Workspace.ID(), "dataplane_id", machineID)
		return fmt.Errorf("%w: %s", api.ErrNotChoosable, machineID)
	}
	ss, done, err := s.d.DB.Read(ctx, c.Workspace)
	if err != nil {
		return err
	}
	d, found, err := s.d.Store.Dataplane(ctx, ss, machineID)
	done()
	if err != nil {
		return err
	}
	if !found || d.RevokedAt != nil {
		return fmt.Errorf("%w: %s is revoked or gone", api.ErrNotChoosable, machineID)
	}
	if !d.Has(api.RoleMCP) {
		return fmt.Errorf("%w: %s runs no MCP servers", api.ErrNotChoosable, machineID)
	}
	return nil
}

// ChooseAny is nil when c may run a connection on any of its workspace's
// machines (ADR-0077): the graph lets c manage them. Placement asks the
// graph of each candidate machine on every start.
func (s *Service) ChooseAny(ctx context.Context, c authn.Caller) error {
	if err := s.off(c.Workspace.ID()); err != nil {
		return fmt.Errorf("%w: %w", api.ErrNotChoosable, err)
	}
	if err := s.requireManage(ctx, c); err != nil {
		return fmt.Errorf("run a connection on any of the workspace's machines: %w", err)
	}
	return nil
}

// Leave is nil when c may move a connection off machineID, or, "", off any
// of its workspace's machines (ADR-0077): who may not put a connection
// there may not take it away either. It asks the graph whether or not the
// deployment runs data planes now.
func (s *Service) Leave(ctx context.Context, c authn.Caller, machineID string) error {
	if machineID == "" {
		if err := s.requireManage(ctx, c); err != nil {
			return fmt.Errorf("move a connection off the workspace's machines: %w", err)
		}
		return nil
	}
	if _, err := uuid.Parse(machineID); err != nil {
		return nil
	}
	ss, done, err := s.d.DB.Read(ctx, c.Workspace)
	if err != nil {
		return err
	}
	d, found, err := s.d.Store.Dataplane(ctx, ss, machineID)
	done()
	if err != nil {
		return err
	}
	if !found || d.RevokedAt != nil {
		return nil
	}
	ok, err := s.d.Graph.Check(ctx, c.GraphSubject(), authz.CanManage, authz.TypeDataplane, machineID)
	if err != nil {
		return err
	}
	if !ok {
		s.d.Log.WarnContext(ctx, "a connection may not leave a data plane the caller may not manage",
			"subject", c.GraphSubject(), "workspace_id", c.Workspace.ID(), "dataplane_id", machineID)
		return fmt.Errorf("move a connection off machine %s: %w", machineID, authz.ErrDenied)
	}
	return nil
}

// Named are the ids of ws's machines, not revoked, called name.
func (s *Service) Named(ctx context.Context, ws scope.Workspace, name string) ([]string, error) {
	ss, done, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return nil, err
	}
	defer done()
	return s.d.Store.Named(ctx, ss, name)
}

// Name is the name of ws's machine id, revoked or not.
func (s *Service) Name(ctx context.Context, ws scope.Workspace, id string) (string, bool, error) {
	ss, done, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return "", false, err
	}
	defer done()
	d, found, err := s.d.Store.Dataplane(ctx, ss, id)
	return d.Name, found, err
}

// Usable is nil when workspaceID may send machineID a workload now.
func (s *Service) Usable(ctx context.Context, workspaceID, machineID string) error {
	if err := s.off(workspaceID); err != nil {
		return fmt.Errorf("%w: %w", api.ErrUnavailable, err)
	}
	ws, err := scope.NewWorkspace(workspaceID, "")
	if err != nil {
		return err
	}
	ss, done, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return err
	}
	d, found, err := s.d.Store.Dataplane(ctx, ss, machineID)
	done()
	if err != nil {
		return err
	}
	if !found || d.RevokedAt != nil {
		return fmt.Errorf("%w: data plane %s is revoked or gone", api.ErrUnavailable, machineID)
	}
	if !d.Has(api.RoleMCP) {
		return fmt.Errorf("%w: data plane %s runs no MCP servers", api.ErrUnavailable, machineID)
	}
	connected, err := s.d.Links.Connected(ctx, []string{machineID})
	if err != nil {
		return fmt.Errorf("read data plane connections: %w", err)
	}
	if !connected[machineID] {
		if d.LastSeenAt != nil && s.d.Now().Sub(*d.LastSeenAt) < s.d.Reconnect {
			return fmt.Errorf("%w: %s", api.ErrReconnecting, machineID)
		}
		return fmt.Errorf("%w: %s", domain.ErrNotConnected, machineID)
	}
	ok, err := s.d.Graph.Check(ctx, workspaceSubject(workspaceID), authz.RelWorkspace, authz.TypeDataplane, machineID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: the graph does not bind data plane %s to workspace %s", api.ErrUnavailable, machineID, workspaceID)
	}
	return nil
}

// UseClients sets the clients a revoked machine unbinds; call it before serving.
func (s *Service) UseClients(c agentsapi.MachineClients) { s.d.Clients = c }

// UseTurns sets what fails the turns of the clients a revoked machine unbinds; call it before serving.
func (s *Service) UseTurns(t runsapi.ClientTurns) { s.d.Turns = t }

func machineOf(d domain.Dataplane) api.Machine {
	return api.Machine{ID: d.ID, WorkspaceID: d.WorkspaceID, Revoked: d.RevokedAt != nil, Roles: d.Roles, Harnesses: d.Harnesses, OwnerID: d.OwnerID}
}

// Machine is the workspace's machine by id.
func (s *Service) Machine(ctx context.Context, workspaceID, machineID string) (api.Machine, bool, error) {
	if s.off(workspaceID) != nil {
		return api.Machine{}, false, nil
	}
	ws, err := scope.NewWorkspace(workspaceID, "")
	if err != nil {
		return api.Machine{}, false, err
	}
	ss, done, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return api.Machine{}, false, err
	}
	defer done()
	d, found, err := s.d.Store.Dataplane(ctx, ss, machineID)
	if err != nil || !found {
		return api.Machine{}, false, err
	}
	return machineOf(d), true, nil
}

// LockedMachine is the session workspace's machine, held against a concurrent revoke
// until the session's transaction ends; false when it has none.
func (s *Service) LockedMachine(ctx context.Context, ss db.Session, machineID string) (api.Machine, bool, error) {
	if s.off(ss.Workspace().ID()) != nil {
		return api.Machine{}, false, nil
	}
	d, found, err := s.d.Store.LockedDataplane(ctx, ss, machineID)
	if err != nil || !found {
		return api.Machine{}, false, err
	}
	return machineOf(d), true, nil
}

// AuthenticateMachine is the live machine key belongs to, which the graph
// still binds to its workspace.
func (s *Service) AuthenticateMachine(ctx context.Context, key string) (api.Machine, error) {
	d, err := s.Authenticate(ctx, key)
	if err != nil {
		return api.Machine{}, err
	}
	if err := s.off(d.WorkspaceID); err != nil {
		return api.Machine{}, fmt.Errorf("%w: %w", domain.ErrKeyRefused, err)
	}
	ok, err := s.d.Graph.Check(ctx, workspaceSubject(d.WorkspaceID), authz.RelWorkspace, authz.TypeDataplane, d.ID)
	if err != nil {
		return api.Machine{}, err
	}
	if !ok {
		return api.Machine{}, fmt.Errorf("%w: the graph does not bind data plane %s to its workspace", domain.ErrKeyRefused, d.ID)
	}
	return machineOf(d), nil
}

// IsRefused reports errors a machine is told as 401.
func IsRefused(err error) bool {
	return errors.Is(err, domain.ErrJoinRefused) || errors.Is(err, domain.ErrKeyRefused)
}
