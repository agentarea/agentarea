// Package service of dataplanes: managing a workspace's own machines, the
// join that admits one, and where the workspace's workloads go (ADR-0075).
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
	LiveDataplanes(ctx context.Context, s db.Session, now time.Time) (int, error)
	SetLabels(ctx context.Context, s db.Session, id string, l map[string]string) (bool, error)
	InsertDataplane(ctx context.Context, s db.Session, d domain.Dataplane, keyHash, keyPrefix string) error
	ListDataplanes(ctx context.Context, s db.Session) ([]domain.Dataplane, error)
	Dataplane(ctx context.Context, s db.Session, id string) (domain.Dataplane, bool, error)
	LockedDataplane(ctx context.Context, s db.Session, id string) (domain.Dataplane, bool, error)
	DataplaneByKeyHash(ctx context.Context, q db.Querier, hash string) (domain.Dataplane, bool, error)
	RevokeDataplane(ctx context.Context, s db.Session, id string, now time.Time) (bool, error)
	Seen(ctx context.Context, s db.Session, id string, h domain.Hello, now time.Time) (bool, error)
	Touch(ctx context.Context, s db.Session, id string, now time.Time) (bool, error)
	Settings(ctx context.Context, s db.Session) (domain.Settings, error)
	PutSettings(ctx context.Context, s db.Session, st domain.Settings, by string, now time.Time) error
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
	// no workspace moves onto its machines.
	Off bool
	// Reconnect is how long after it was last seen alive a machine without a
	// socket may still come back before it is lost.
	Reconnect time.Duration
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

// CreateJoinToken issues a join token; its secret is returned once. Every
// machine it admits carries its labels.
func (s *Service) CreateJoinToken(ctx context.Context, c authn.Caller, req domain.NewJoinToken) (domain.JoinToken, string, error) {
	if err := s.requireManage(ctx, c); err != nil {
		return domain.JoinToken{}, "", err
	}
	if s.d.Off {
		return domain.JoinToken{}, "", domain.ErrOff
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
	if err := domain.ValidateLabels(req.Labels); err != nil {
		return domain.JoinToken{}, "", err
	}
	secret, prefix, hash, err := domain.NewSecret(domain.JoinTokenKind)
	if err != nil {
		return domain.JoinToken{}, "", err
	}
	t := domain.JoinToken{ID: uuid.NewString(), WorkspaceID: c.Workspace.ID(), Name: name, Prefix: prefix,
		CreatedBy: c.UserID, CreatedAt: now, ExpiresAt: req.ExpiresAt, Labels: req.Labels, MaxUses: req.MaxUses}
	if t.Labels == nil {
		t.Labels = map[string]string{}
	}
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
	if err := s.requireManage(ctx, c); err != nil {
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
	if err := s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, ss db.Session) error {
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
	if _, err := authz.DeleteIdempotent(ctx, s.d.Graph, boundTuple(c.Workspace.ID(), id)); err != nil {
		return fmt.Errorf("unbind data plane %s from its workspace: %w", id, err)
	}
	for _, client := range unbound {
		if err := s.d.Turns.StopClientTurns(ctx, c.Workspace, client, "The machine this client's turns ran on was revoked."); err != nil {
			return fmt.Errorf("stop the turns of client %s on revoked data plane %s: %w", client, id, err)
		}
	}
	if err := s.d.Links.Disconnect(ctx, id); err != nil {
		return fmt.Errorf("drop the socket of data plane %s: %w", id, err)
	}
	s.d.Log.InfoContext(ctx, "data plane revoked", "dataplane_id", id, "workspace_id", c.Workspace.ID(), "by", c.UserID)
	return nil
}

// SetDataplaneLabels replaces the labels placement selects a machine by.
func (s *Service) SetDataplaneLabels(ctx context.Context, c authn.Caller, id string, labels map[string]string) (Machine, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Machine{}, domain.ErrDataplaneNotFound
	}
	ok, err := s.d.Graph.Check(ctx, c.GraphSubject(), authz.CanManage, authz.TypeDataplane, id)
	if err != nil {
		return Machine{}, err
	}
	if !ok {
		return Machine{}, domain.ErrDataplaneNotFound
	}
	if err := domain.ValidateLabels(labels); err != nil {
		return Machine{}, err
	}
	if labels == nil {
		labels = map[string]string{}
	}
	var d domain.Dataplane
	if err := s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, ss db.Session) error {
		found, err := s.d.Store.SetLabels(ctx, ss, id, labels)
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrDataplaneNotFound
		}
		d, found, err = s.d.Store.Dataplane(ctx, ss, id)
		if err == nil && !found {
			return domain.ErrDataplaneNotFound
		}
		return err
	}); err != nil {
		return Machine{}, err
	}
	connected, err := s.d.Links.Connected(ctx, []string{id})
	if err != nil {
		return Machine{}, fmt.Errorf("read data plane connections: %w", err)
	}
	s.d.Log.InfoContext(ctx, "data plane labels set", "dataplane_id", id, "workspace_id", c.Workspace.ID(), "by", c.UserID)
	return Machine{Dataplane: d, Connected: connected[id]}, nil
}

// Settings is where the workspace's workloads run.
func (s *Service) Settings(ctx context.Context, c authn.Caller) (domain.Settings, error) {
	if err := s.requireManage(ctx, c); err != nil {
		return domain.Settings{}, err
	}
	return s.settings(ctx, c.Workspace)
}

func (s *Service) settings(ctx context.Context, ws scope.Workspace) (domain.Settings, error) {
	ss, done, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return domain.Settings{}, err
	}
	defer done()
	return s.d.Store.Settings(ctx, ss)
}

// PutSettings changes where the workspace's workloads run. Running workloads
// stay where they are until they stop.
func (s *Service) PutSettings(ctx context.Context, c authn.Caller, st domain.Settings) (domain.Settings, error) {
	if err := s.requireManage(ctx, c); err != nil {
		return domain.Settings{}, err
	}
	if st.Selector == nil {
		st.Selector = domain.Selector{}
	}
	if err := st.Validate(); err != nil {
		return domain.Settings{}, err
	}
	if s.d.Off && st.Execution == domain.ExecutionDataplanes {
		return domain.Settings{}, domain.ErrOff
	}
	if err := s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, ss db.Session) error {
		return s.d.Store.PutSettings(ctx, ss, st, c.UserID, s.d.Now().UTC())
	}); err != nil {
		return domain.Settings{}, err
	}
	return st, nil
}

// Join trades a join token for a new machine's own key. Any token that does
// not admit is domain.ErrJoinRefused, whatever the reason.
func (s *Service) Join(ctx context.Context, req domain.JoinRequest) (domain.Joined, error) {
	if !domain.IsSecret(req.Token, domain.JoinTokenKind) {
		return domain.Joined{}, domain.ErrJoinRefused
	}
	if err := validMachine(req.Name, req.Labels); err != nil {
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
	ws, err := scope.NewWorkspace(t.WorkspaceID, "")
	if err != nil {
		return domain.Joined{}, err
	}
	key, keyPrefix, keyHash, err := domain.NewSecret(domain.KeyKind)
	if err != nil {
		return domain.Joined{}, err
	}
	d := domain.Dataplane{ID: uuid.NewString(), WorkspaceID: t.WorkspaceID, JoinTokenID: t.ID, Name: strings.TrimSpace(req.Name),
		Labels: t.Labels, ReportedLabels: req.Labels, Version: req.Version, Backend: req.Backend, CreatedAt: now}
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
		live, err := s.d.Store.LiveDataplanes(ctx, ss, now)
		if err != nil {
			return err
		}
		if live >= s.d.MaxMachines {
			s.d.Log.WarnContext(ctx, "data plane join refused", "join_token_id", t.ID, "workspace_id", t.WorkspaceID, "reason", "machine cap", "cap", s.d.MaxMachines)
			return domain.ErrMachineLimit
		}
		if err := s.d.Store.InsertDataplane(ctx, ss, d, keyHash, keyPrefix); err != nil {
			return err
		}
		// The binding is written before the row commits: a machine the graph
		// does not bind is never stored.
		_, err = authz.WriteIdempotent(ctx, s.d.Graph, boundTuple(t.WorkspaceID, d.ID))
		return err
	}); err != nil {
		return domain.Joined{}, fmt.Errorf("register data plane: %w", err)
	}
	s.d.Log.InfoContext(ctx, "data plane joined", "dataplane_id", d.ID, "workspace_id", d.WorkspaceID, "join_token_id", t.ID, "name", d.Name)
	return domain.Joined{ID: d.ID, WorkspaceID: d.WorkspaceID, Key: key}, nil
}

func validMachine(name string, labels map[string]string) error {
	if n := strings.TrimSpace(name); n == "" || len(n) > 255 {
		return &domain.InvalidError{Msg: "a data plane needs a name of at most 255 characters"}
	}
	return domain.ValidateLabels(labels)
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
	if !domain.IsSecret(key, domain.KeyKind) {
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

// Hello records what an authenticated machine said when its socket opened.
func (s *Service) Hello(ctx context.Context, d domain.Dataplane, h domain.Hello) error {
	ws, err := scope.NewWorkspace(d.WorkspaceID, "")
	if err != nil {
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

// Alive records that a machine's socket still lives; domain.ErrRevoked once
// it is revoked, which closes the socket as revoked.
func (s *Service) Alive(ctx context.Context, workspaceID, machineID string) error {
	ws, err := scope.NewWorkspace(workspaceID, "")
	if err != nil {
		return err
	}
	return s.d.DB.Write(ctx, ws, func(ctx context.Context, ss db.Session) error {
		ok, err := s.d.Store.Touch(ctx, ss, machineID, s.d.Now().UTC())
		if err == nil && !ok {
			return fmt.Errorf("%w: %s", domain.ErrRevoked, machineID)
		}
		return err
	})
}

// Placement is where workspaceID's workloads go: on its machines when it
// chose them, those connected, its selector admits and the graph binds to it.
func (s *Service) Placement(ctx context.Context, workspaceID string) (api.Placement, error) {
	ws, err := scope.NewWorkspace(workspaceID, "")
	if err != nil {
		return api.Placement{}, err
	}
	st, all, err := s.placementRead(ctx, ws)
	if err != nil {
		return api.Placement{}, err
	}
	if st.Execution != domain.ExecutionDataplanes {
		return api.Placement{}, nil
	}
	var ids []string
	for _, d := range all {
		if slices.Contains(d.Roles, api.RoleMCP) && st.Selector.Matches(d.Labels) {
			ids = append(ids, d.ID)
		}
	}
	connected, err := s.d.Links.Connected(ctx, ids)
	if err != nil {
		return api.Placement{}, fmt.Errorf("read data plane connections: %w", err)
	}
	live := make([]string, 0, len(ids))
	for _, id := range ids {
		if connected[id] {
			live = append(live, id)
		}
	}
	bound, err := authz.AllowedOf(ctx, s.d.Graph, workspaceSubject(workspaceID), authz.RelWorkspace, authz.TypeDataplane, live)
	if err != nil {
		return api.Placement{}, err
	}
	return api.Placement{OnMachines: true, Connected: bound}, nil
}

// placementRead is the workspace's execution and, when it runs on its
// machines, those not revoked: one read, as it runs on every start.
func (s *Service) placementRead(ctx context.Context, ws scope.Workspace) (domain.Settings, []domain.Dataplane, error) {
	ss, done, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return domain.Settings{}, nil, err
	}
	defer done()
	st, err := s.d.Store.Settings(ctx, ss)
	if err != nil {
		return domain.Settings{}, nil, fmt.Errorf("read the workspace's execution: %w", err)
	}
	if st.Execution != domain.ExecutionDataplanes {
		return st, nil, nil
	}
	all, err := s.d.Store.ListDataplanes(ctx, ss)
	return st, all, err
}

// Stranded is, on a deployment without data planes, whether a workspace's
// workloads run on its machines, which it then cannot start: one read of its
// execution on every start.
func (s *Service) Stranded(ctx context.Context, workspaceID string) (bool, error) {
	ws, err := scope.NewWorkspace(workspaceID, "")
	if err != nil {
		return false, err
	}
	st, err := s.settings(ctx, ws)
	if err != nil {
		return false, fmt.Errorf("read the workspace's execution: %w", err)
	}
	return st.Execution == domain.ExecutionDataplanes, nil
}

// Usable is nil when workspaceID may send machineID a workload now.
func (s *Service) Usable(ctx context.Context, workspaceID, machineID string) error {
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
	if !slices.Contains(d.Roles, api.RoleMCP) {
		return fmt.Errorf("%w: data plane %s hosts no MCP workloads", api.ErrUnavailable, machineID)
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
	return api.Machine{ID: d.ID, WorkspaceID: d.WorkspaceID, Revoked: d.RevokedAt != nil, Roles: d.Roles, Harnesses: d.Harnesses}
}

// Machine is the workspace's machine by id.
func (s *Service) Machine(ctx context.Context, workspaceID, machineID string) (api.Machine, bool, error) {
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
