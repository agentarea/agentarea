package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
)

// Versions reads and appends an agent's versions; none is ever changed.
type Versions struct{}

func fromInt4(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}

// Add appends v as the agent's version v.Number.
func (Versions) Add(ctx context.Context, s db.Session, agent uuid.UUID, v domain.Version) error {
	spec, err := json.Marshal(v.Spec)
	if err != nil {
		return err
	}
	acting, err := nullUUID(v.ActingAgentID)
	if err != nil {
		return err
	}
	restored := pgtype.Int4{}
	if v.RestoredFrom != nil {
		restored = pgtype.Int4{Int32: int32(*v.RestoredFrom), Valid: true}
	}
	return New(s.Q()).AgentVersionInsert(ctx, AgentVersionInsertParams{
		ID: uuid.New(), WorkspaceID: s.Workspace().ID(), AgentID: agent, Number: int32(v.Number), Spec: spec, Changes: v.Changes,
		Origin: v.Origin, RestoredFrom: restored, CreatedBy: v.CreatedBy, ActingAgentID: acting,
		CreatedAt: pgtype.Timestamptz{Time: v.CreatedAt, Valid: true},
	})
}

func versionSpec(number int32, raw []byte) (domain.VersionSpec, error) {
	var out domain.VersionSpec
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("agent version %d does not parse: %w", number, err)
	}
	return out, nil
}

// Latest is the newest version's number and state, false when the agent has none.
func (Versions) Latest(ctx context.Context, s db.Session, agent uuid.UUID) (int, domain.VersionSpec, bool, error) {
	r, err := New(s.Q()).AgentVersionLatest(ctx, AgentVersionLatestParams{WorkspaceID: s.Workspace().ID(), AgentID: agent})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.VersionSpec{}, false, nil
	}
	if err != nil {
		return 0, domain.VersionSpec{}, false, err
	}
	spec, err := versionSpec(r.Number, r.Spec)
	return int(r.Number), spec, err == nil, err
}

// Number is the newest version's number, 0 when the agent has none.
func (Versions) Number(ctx context.Context, s db.Session, agent uuid.UUID) (int, error) {
	n, err := New(s.Q()).AgentVersionNumber(ctx, AgentVersionNumberParams{WorkspaceID: s.Workspace().ID(), AgentID: agent})
	return int(n), err
}

// Get is one version with its state, false when the agent has no such number.
func (Versions) Get(ctx context.Context, s db.Session, agent uuid.UUID, number int) (domain.Version, bool, error) {
	r, err := New(s.Q()).AgentVersionGet(ctx, AgentVersionGetParams{WorkspaceID: s.Workspace().ID(), AgentID: agent, Number: int32(number)})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Version{}, false, nil
	}
	if err != nil {
		return domain.Version{}, false, err
	}
	spec, err := versionSpec(r.Number, r.Spec)
	return domain.Version{Number: int(r.Number), Spec: spec, Changes: r.Changes, Origin: r.Origin, RestoredFrom: fromInt4(r.RestoredFrom),
		CreatedBy: r.CreatedBy, ActingAgentID: fromNullUUID(r.ActingAgentID), CreatedAt: r.CreatedAt.Time}, err == nil, err
}

// List is every version without its state, newest first.
func (Versions) List(ctx context.Context, s db.Session, agent uuid.UUID) ([]domain.Version, error) {
	rows, err := New(s.Q()).AgentVersionList(ctx, AgentVersionListParams{WorkspaceID: s.Workspace().ID(), AgentID: agent})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Version, len(rows))
	for i, r := range rows {
		out[i] = domain.Version{Number: int(r.Number), Changes: r.Changes, Origin: r.Origin, RestoredFrom: fromInt4(r.RestoredFrom),
			CreatedBy: r.CreatedBy, ActingAgentID: fromNullUUID(r.ActingAgentID), CreatedAt: r.CreatedAt.Time}
	}
	return out, nil
}

// AgentsWithSkill locks and names the workspace's agents that have the skill attached.
func (Versions) AgentsWithSkill(ctx context.Context, s db.Session, skill uuid.UUID) ([]uuid.UUID, error) {
	return New(s.Q()).AgentsWithSkill(ctx, AgentsWithSkillParams{WorkspaceID: s.Workspace().ID(), SkillID: skill})
}

// FollowSkill makes every agent of the workspace held at a version of the skill follow it again.
func (Versions) FollowSkill(ctx context.Context, s db.Session, skill uuid.UUID) error {
	return New(s.Q()).UnpinSkill(ctx, UnpinSkillParams{WorkspaceID: s.Workspace().ID(), SkillID: skill})
}

// HoldSkill keeps the agent at one version of an attached skill; nil follows the skill.
func (Versions) HoldSkill(ctx context.Context, s db.Session, agent, skill uuid.UUID, version *string) error {
	v, err := nullUUID(version)
	if err != nil {
		return err
	}
	return New(s.Q()).PinAgentSkill(ctx, PinAgentSkillParams{SkillVersionID: v, WorkspaceID: s.Workspace().ID(), AgentID: agent, SkillID: skill})
}
