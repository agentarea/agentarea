package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

// Store is the dataplanes repository.
type Store struct{}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func optTS(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return ts(*t)
}

func fromTS(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func wsID(s db.Session) string { return s.Workspace().ID() }

func parseID(id string) (uuid.UUID, bool) {
	u, err := uuid.Parse(id)
	return u, err == nil
}

func names(raw []byte) ([]string, error) {
	out := []string{}
	if len(raw) == 0 {
		return out, nil
	}
	err := json.Unmarshal(raw, &out)
	return out, err
}

func encodeNames(v []string) ([]byte, error) {
	if v == nil {
		v = []string{}
	}
	return json.Marshal(v)
}

func token(id uuid.UUID, ws, name, prefix, by string, created, expires, revoked pgtype.Timestamptz,
	maxUses pgtype.Int4, uses int32) domain.JoinToken {
	t := domain.JoinToken{ID: id.String(), WorkspaceID: ws, Name: name, Prefix: prefix, CreatedBy: by,
		CreatedAt: created.Time, ExpiresAt: fromTS(expires), RevokedAt: fromTS(revoked), Uses: int(uses)}
	if maxUses.Valid {
		n := int(maxUses.Int32)
		t.MaxUses = &n
	}
	return t
}

// InsertJoinToken stores t under the session's workspace, by its secret's hash.
func (Store) InsertJoinToken(ctx context.Context, s db.Session, t domain.JoinToken, hash string) error {
	id, ok := parseID(t.ID)
	if !ok {
		return fmt.Errorf("join token id %q is not a uuid", t.ID)
	}
	var maxUses pgtype.Int4
	if t.MaxUses != nil {
		maxUses = pgtype.Int4{Int32: int32(*t.MaxUses), Valid: true}
	}
	return New(s.Q()).InsertJoinToken(ctx, InsertJoinTokenParams{ID: id, WorkspaceID: wsID(s), Name: t.Name,
		TokenHash: hash, TokenPrefix: t.Prefix, CreatedBy: t.CreatedBy, CreatedAt: ts(t.CreatedAt), ExpiresAt: optTS(t.ExpiresAt),
		MaxUses: maxUses})
}

// ListJoinTokens is the workspace's tokens, newest first, revoked ones too.
func (Store) ListJoinTokens(ctx context.Context, s db.Session) ([]domain.JoinToken, error) {
	rows, err := New(s.Q()).ListJoinTokens(ctx, wsID(s))
	if err != nil {
		return nil, err
	}
	out := make([]domain.JoinToken, 0, len(rows))
	for _, r := range rows {
		out = append(out, token(r.ID, r.WorkspaceID, r.Name, r.TokenPrefix, r.CreatedBy, r.CreatedAt, r.ExpiresAt, r.RevokedAt, r.MaxUses, r.Uses))
	}
	return out, nil
}

// RevokeJoinToken revokes one of the workspace's tokens; false when it has none by id.
func (Store) RevokeJoinToken(ctx context.Context, s db.Session, id string, now time.Time) (bool, error) {
	u, ok := parseID(id)
	if !ok {
		return false, nil
	}
	n, err := New(s.Q()).RevokeJoinToken(ctx, RevokeJoinTokenParams{Now: ts(now), WorkspaceID: wsID(s), ID: u})
	return n == 1, err
}

// JoinTokenByHash finds a token of any workspace by its secret's hash: a
// machine joining has no workspace yet (db.Global).
func (Store) JoinTokenByHash(ctx context.Context, q db.Querier, hash string) (domain.JoinToken, bool, error) {
	r, err := New(q).JoinTokenByHash(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.JoinToken{}, false, nil
	}
	if err != nil {
		return domain.JoinToken{}, false, err
	}
	return token(r.ID, r.WorkspaceID, r.Name, r.TokenPrefix, r.CreatedBy, r.CreatedAt, r.ExpiresAt, r.RevokedAt, r.MaxUses, r.Uses), true, nil
}

// UseJoinToken counts one machine against the token; false when it is
// revoked or has admitted its maximum.
func (Store) UseJoinToken(ctx context.Context, s db.Session, id string) (bool, error) {
	u, ok := parseID(id)
	if !ok {
		return false, nil
	}
	n, err := New(s.Q()).UseJoinToken(ctx, UseJoinTokenParams{WorkspaceID: wsID(s), ID: u})
	return n == 1, err
}

// LockJoins holds the workspace's joins until the transaction ends: two at
// once cannot both count a place under the cap.
func (Store) LockJoins(ctx context.Context, s db.Session) error {
	return New(s.Q()).LockJoins(ctx, wsID(s))
}

// LiveDataplanes counts the workspace's machines that hold a place under its
// cap at now (domain.SeenWithin, domain.JoinedWithin).
func (Store) LiveDataplanes(ctx context.Context, s db.Session, now time.Time) (int, error) {
	n, err := New(s.Q()).CountLiveDataplanes(ctx, CountLiveDataplanesParams{WorkspaceID: wsID(s),
		SeenSince: ts(now.Add(-domain.SeenWithin)), JoinedSince: ts(now.Add(-domain.JoinedWithin))})
	return int(n), err
}

// InsertDataplane stores a joined machine under the session's workspace, by its key's hash.
func (Store) InsertDataplane(ctx context.Context, s db.Session, d domain.Dataplane, keyHash, keyPrefix string) error {
	id, ok := parseID(d.ID)
	if !ok {
		return fmt.Errorf("data plane id %q is not a uuid", d.ID)
	}
	var join uuid.NullUUID
	if u, ok := parseID(d.JoinTokenID); ok {
		join = uuid.NullUUID{UUID: u, Valid: true}
	}
	return New(s.Q()).InsertDataplane(ctx, InsertDataplaneParams{ID: id, WorkspaceID: wsID(s), JoinTokenID: join, Name: d.Name,
		KeyHash: keyHash, KeyPrefix: keyPrefix, Version: d.Version, Backend: d.Backend, CreatedAt: ts(d.CreatedAt)})
}

func dataplane(id uuid.UUID, ws string, join uuid.NullUUID, name, version, backend string,
	created, seen, revoked pgtype.Timestamptz, rawRoles, rawHarnesses []byte) (domain.Dataplane, error) {
	roles, err := names(rawRoles)
	if err != nil {
		return domain.Dataplane{}, fmt.Errorf("decode data plane roles: %w", err)
	}
	harnesses, err := names(rawHarnesses)
	if err != nil {
		return domain.Dataplane{}, fmt.Errorf("decode data plane harnesses: %w", err)
	}
	d := domain.Dataplane{ID: id.String(), WorkspaceID: ws, Name: name, Version: version, Backend: backend,
		Roles: roles, Harnesses: harnesses, CreatedAt: created.Time, LastSeenAt: fromTS(seen), RevokedAt: fromTS(revoked)}
	if join.Valid {
		d.JoinTokenID = join.UUID.String()
	}
	return d, nil
}

// withCapacity is d with the capacity its machine last reported, if any.
func withCapacity(d domain.Dataplane, total, available, def pgtype.Int8, cpus pgtype.Int4, at pgtype.Timestamptz) domain.Dataplane {
	if !total.Valid || !available.Valid || !def.Valid {
		return d
	}
	d.Capacity = &api.Capacity{MemoryTotalBytes: total.Int64, MemoryAvailableBytes: available.Int64, DefaultMemoryBytes: def.Int64,
		CPUs: int(cpus.Int32)}
	d.CapacityAt = fromTS(at)
	return d
}

// ListDataplanes is the workspace's machines not revoked, oldest first.
func (Store) ListDataplanes(ctx context.Context, s db.Session) ([]domain.Dataplane, error) {
	rows, err := New(s.Q()).ListDataplanes(ctx, wsID(s))
	if err != nil {
		return nil, err
	}
	out := make([]domain.Dataplane, 0, len(rows))
	for _, r := range rows {
		d, err := dataplane(r.ID, r.WorkspaceID, r.JoinTokenID, r.Name, r.Version, r.Backend, r.CreatedAt, r.LastSeenAt, r.RevokedAt, r.Roles, r.Harnesses)
		if err != nil {
			return nil, err
		}
		out = append(out, withCapacity(d, r.MemoryTotalBytes, r.MemoryAvailableBytes, r.DefaultMemoryBytes, r.Cpus, r.CapacityAt))
	}
	return out, nil
}

// Dataplane is one machine of the workspace; false when it has none by id.
func (Store) Dataplane(ctx context.Context, s db.Session, id string) (domain.Dataplane, bool, error) {
	u, ok := parseID(id)
	if !ok {
		return domain.Dataplane{}, false, nil
	}
	r, err := New(s.Q()).DataplaneByID(ctx, DataplaneByIDParams{WorkspaceID: wsID(s), ID: u})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Dataplane{}, false, nil
	}
	if err != nil {
		return domain.Dataplane{}, false, err
	}
	d, err := dataplane(r.ID, r.WorkspaceID, r.JoinTokenID, r.Name, r.Version, r.Backend, r.CreatedAt, r.LastSeenAt, r.RevokedAt, r.Roles, r.Harnesses)
	if err != nil {
		return domain.Dataplane{}, false, err
	}
	return withCapacity(d, r.MemoryTotalBytes, r.MemoryAvailableBytes, r.DefaultMemoryBytes, r.Cpus, r.CapacityAt), true, nil
}

// LockedDataplane is Dataplane held against a concurrent revoke until the session's
// transaction ends, so that what is checked is what the transaction writes against.
func (Store) LockedDataplane(ctx context.Context, s db.Session, id string) (domain.Dataplane, bool, error) {
	u, ok := parseID(id)
	if !ok {
		return domain.Dataplane{}, false, nil
	}
	r, err := New(s.Q()).LockedDataplaneByID(ctx, LockedDataplaneByIDParams{WorkspaceID: wsID(s), ID: u})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Dataplane{}, false, nil
	}
	if err != nil {
		return domain.Dataplane{}, false, err
	}
	d, err := dataplane(r.ID, r.WorkspaceID, r.JoinTokenID, r.Name, r.Version, r.Backend, r.CreatedAt, r.LastSeenAt, r.RevokedAt, r.Roles, r.Harnesses)
	if err != nil {
		return domain.Dataplane{}, false, err
	}
	return withCapacity(d, r.MemoryTotalBytes, r.MemoryAvailableBytes, r.DefaultMemoryBytes, r.Cpus, r.CapacityAt), true, nil
}

// Named are the ids of the workspace's machines, not revoked, called name, oldest first.
func (Store) Named(ctx context.Context, s db.Session, name string) ([]string, error) {
	ids, err := New(s.Q()).DataplanesNamed(ctx, DataplanesNamedParams{WorkspaceID: wsID(s), Name: name})
	if err != nil {
		return nil, err
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out, nil
}

// DataplaneByKeyHash finds a machine of any workspace by its key's hash: a
// socket names no workspace (db.Global).
func (Store) DataplaneByKeyHash(ctx context.Context, q db.Querier, hash string) (domain.Dataplane, bool, error) {
	r, err := New(q).DataplaneByKeyHash(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Dataplane{}, false, nil
	}
	if err != nil {
		return domain.Dataplane{}, false, err
	}
	d, err := dataplane(r.ID, r.WorkspaceID, r.JoinTokenID, r.Name, r.Version, r.Backend, r.CreatedAt, r.LastSeenAt, r.RevokedAt, r.Roles, r.Harnesses)
	if err != nil {
		return domain.Dataplane{}, false, err
	}
	return withCapacity(d, r.MemoryTotalBytes, r.MemoryAvailableBytes, r.DefaultMemoryBytes, r.Cpus, r.CapacityAt), true, nil
}

// RevokeDataplane revokes one of the workspace's machines; false when it has none by id.
func (Store) RevokeDataplane(ctx context.Context, s db.Session, id string, now time.Time) (bool, error) {
	u, ok := parseID(id)
	if !ok {
		return false, nil
	}
	n, err := New(s.Q()).RevokeDataplane(ctx, RevokeDataplaneParams{Now: ts(now), WorkspaceID: wsID(s), ID: u})
	return n == 1, err
}

// Seen records what a machine said when its socket opened; false when it is revoked or gone.
func (Store) Seen(ctx context.Context, s db.Session, id string, h domain.Hello, now time.Time) (bool, error) {
	u, ok := parseID(id)
	if !ok {
		return false, nil
	}
	p := SeenDataplaneParams{Name: h.Name, Version: h.Version, Backend: h.Backend, Now: ts(now), WorkspaceID: wsID(s), ID: u}
	if c := h.Capacity; c != nil {
		p.MemoryTotalBytes, p.MemoryAvailableBytes, p.DefaultMemoryBytes = int8Of(c.MemoryTotalBytes), int8Of(c.MemoryAvailableBytes), int8Of(c.DefaultMemoryBytes)
		p.Cpus = pgtype.Int4{Int32: int32(min(c.CPUs, math.MaxInt32)), Valid: c.CPUs > 0}
	}
	roles, err := encodeNames(h.RolesOrMCP())
	if err != nil {
		return false, err
	}
	harnesses, err := encodeNames(h.Harnesses)
	if err != nil {
		return false, err
	}
	p.Roles, p.Harnesses = roles, harnesses
	n, err := New(s.Q()).SeenDataplane(ctx, p)
	return n == 1, err
}

func int8Of(v int64) pgtype.Int8 { return pgtype.Int8{Int64: v, Valid: true} }

// Touch records that the machine's socket still lives, and the capacity it
// reports now unless c is nil; false when it is revoked or gone.
func (Store) Touch(ctx context.Context, s db.Session, id string, c *api.Capacity, now time.Time) (bool, error) {
	u, ok := parseID(id)
	if !ok {
		return false, nil
	}
	if c == nil {
		n, err := New(s.Q()).TouchDataplane(ctx, TouchDataplaneParams{Now: ts(now), WorkspaceID: wsID(s), ID: u})
		return n == 1, err
	}
	n, err := New(s.Q()).TouchDataplaneCapacity(ctx, TouchDataplaneCapacityParams{Now: ts(now), MemoryTotalBytes: int8Of(c.MemoryTotalBytes),
		MemoryAvailableBytes: int8Of(c.MemoryAvailableBytes), DefaultMemoryBytes: int8Of(c.DefaultMemoryBytes),
		Cpus: pgtype.Int4{Int32: int32(min(c.CPUs, math.MaxInt32)), Valid: c.CPUs > 0}, WorkspaceID: wsID(s), ID: u})
	return n == 1, err
}

func credential(r DataplaneRegistryCredential) domain.RegistryCredential {
	return domain.RegistryCredential{ID: r.ID.String(), WorkspaceID: r.WorkspaceID, Registry: r.Registry, Username: r.Username,
		SecretID: r.SecretID.String(), CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt.Time}
}

// InsertRegistryCredential stores c under the session's workspace;
// domain.ErrRegistryCredentialExists when it has one for the registry.
func (Store) InsertRegistryCredential(ctx context.Context, s db.Session, c domain.RegistryCredential) error {
	id, ok := parseID(c.ID)
	if !ok {
		return fmt.Errorf("registry credential id %q is not a uuid", c.ID)
	}
	secret, ok := parseID(c.SecretID)
	if !ok {
		return fmt.Errorf("secret id %q is not a uuid", c.SecretID)
	}
	err := New(s.Q()).InsertRegistryCredential(ctx, InsertRegistryCredentialParams{ID: id, WorkspaceID: wsID(s), Registry: c.Registry,
		Username: c.Username, SecretID: secret, CreatedBy: c.CreatedBy, CreatedAt: ts(c.CreatedAt)})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "uq_dataplane_registry_credentials_registry" {
		return domain.ErrRegistryCredentialExists
	}
	return err
}

// ListRegistryCredentials is the workspace's credentials by registry.
func (Store) ListRegistryCredentials(ctx context.Context, s db.Session) ([]domain.RegistryCredential, error) {
	rows, err := New(s.Q()).ListRegistryCredentials(ctx, wsID(s))
	if err != nil {
		return nil, err
	}
	out := make([]domain.RegistryCredential, 0, len(rows))
	for _, r := range rows {
		out = append(out, credential(r))
	}
	return out, nil
}

// RegistryCredentialFor is the workspace's credential for registry; false when it has none.
func (Store) RegistryCredentialFor(ctx context.Context, s db.Session, registry string) (domain.RegistryCredential, bool, error) {
	r, err := New(s.Q()).RegistryCredentialFor(ctx, RegistryCredentialForParams{WorkspaceID: wsID(s), Registry: registry})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.RegistryCredential{}, false, nil
	}
	if err != nil {
		return domain.RegistryCredential{}, false, err
	}
	return credential(r), true, nil
}

// DeleteRegistryCredential removes one of the workspace's credentials; false when it has none by id.
func (Store) DeleteRegistryCredential(ctx context.Context, s db.Session, id string) (bool, error) {
	u, ok := parseID(id)
	if !ok {
		return false, nil
	}
	n, err := New(s.Q()).DeleteRegistryCredential(ctx, DeleteRegistryCredentialParams{WorkspaceID: wsID(s), ID: u})
	return n == 1, err
}

// MachinesJoinedBy is every live machine, of any workspace, that joined with a token userID made.
func (Store) MachinesJoinedBy(ctx context.Context, q db.Querier, userID string) ([]domain.Dataplane, error) {
	rows, err := New(q).MachinesJoinedBy(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Dataplane, 0, len(rows))
	for _, r := range rows {
		out = append(out, domain.Dataplane{ID: r.ID.String(), WorkspaceID: r.WorkspaceID, Name: r.Name})
	}
	return out, nil
}
