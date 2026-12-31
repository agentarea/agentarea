package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/store"
)

func versions() store.Versions { return store.Versions{} }

// versionChange is why an agent changed: who by, and for a restore the version
// it goes back to and the skill versions to hold the agent at.
type versionChange struct {
	origin        string
	userID        string
	actingAgentID *string
	restoredFrom  *int
	heldSkills    map[uuid.UUID]*string
}

func changeBy(c authn.Caller, origin string) versionChange {
	ch := versionChange{origin: origin, userID: c.UserID}
	if c.ActsAsAgent() {
		ch.actingAgentID = &c.Subject.ID
	}
	return ch
}

// recordVersion appends the agent's state as its next version, in the write
// that changed it; a write that changed nothing a run acts on adds none.
// approvals are the targets that write set, nil when it left them alone. The
// caller holds the agent's row lock, so numbers never collide.
func (s *Service) recordVersion(ctx context.Context, sess db.Session, id uuid.UUID, approvals *[]string, ch versionChange) error {
	a, ok, err := s.store.Get(ctx, sess, id)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrAgentNotFound
	}
	if a.Skills, err = s.store.Skills(ctx, sess, id); err != nil {
		return err
	}
	number, prev, has, err := versions().Latest(ctx, sess, id)
	if err != nil {
		return err
	}
	targets := prev.Approvals
	if approvals != nil {
		targets = *approvals
	} else if !has {
		if targets, err = s.approvalTargets(ctx, sess.Workspace(), id); err != nil {
			return err
		}
	}
	v := domain.Version{Number: number + 1, Spec: domain.VersionSpecOf(a, targets), Changes: []string{}, Origin: ch.origin,
		RestoredFrom: ch.restoredFrom, CreatedBy: ch.userID, ActingAgentID: ch.actingAgentID, CreatedAt: s.d.Now()}
	if has {
		if v.Changes = v.Spec.ChangesFrom(prev); len(v.Changes) == 0 {
			return nil
		}
	}
	if err := versions().Add(ctx, sess, id, v); err != nil {
		return fmt.Errorf("record version %d of agent %s: %w", v.Number, id, err)
	}
	return nil
}

// skillMoved records a version of each agent whose skill now points at another
// package; an agent held at an earlier version of the skill follows it again.
func (s *Service) skillMoved(ctx context.Context, sess db.Session, userID string, skill uuid.UUID) error {
	ids, err := versions().AgentsWithSkill(ctx, sess, skill)
	if err != nil || len(ids) == 0 {
		return err
	}
	if err := versions().FollowSkill(ctx, sess, skill); err != nil {
		return err
	}
	return s.recordVersions(ctx, sess, ids, versionChange{origin: domain.VersionSkill, userID: userID})
}

func (s *Service) recordVersions(ctx context.Context, sess db.Session, agents []uuid.UUID, ch versionChange) error {
	for _, id := range agents {
		if err := s.recordVersion(ctx, sess, id, nil, ch); err != nil {
			return err
		}
	}
	return nil
}

// Missing is something a version used that the workspace no longer has: a
// model, client, skill, connection, agent or tool.
type Missing struct{ Kind, ID, Name string }

// VersionView is a version with its tools as the editor reads them, and what
// going back to it would leave out.
type VersionView struct {
	domain.Version
	Tools   []domain.Tool
	Missing []Missing
	Current bool
}

// VersionMissingError refuses going back to a version that used things the
// workspace no longer has, until the caller accepts going without them.
type VersionMissingError struct {
	Number  int
	Missing []Missing
}

func (e *VersionMissingError) Error() string {
	return fmt.Sprintf("Version %d used things this workspace no longer has; pass skip_missing to restore it without them", e.Number)
}

// ErrVersionNotFound: the agent has no version with that number.
var ErrVersionNotFound = &domain.NotFoundError{Message: "Agent version not found"}

// Versions lists the agent's versions without their state, newest first; the first is current.
func (s *Service) Versions(ctx context.Context, c authn.Caller, identifier string) ([]domain.Version, error) {
	id, err := s.resolveNeeding(ctx, c, identifier, "read")
	if err != nil {
		return nil, err
	}
	var out []domain.Version
	err = s.read(ctx, c.Workspace, func(sess db.Session) error {
		var err error
		out, err = versions().List(ctx, sess, id)
		return err
	})
	return out, err
}

// Version is one version with its state.
func (s *Service) Version(ctx context.Context, c authn.Caller, identifier string, number int) (VersionView, error) {
	id, err := s.resolveNeeding(ctx, c, identifier, "read")
	if err != nil {
		return VersionView{}, err
	}
	return s.version(ctx, c, id, number)
}

func (s *Service) version(ctx context.Context, c authn.Caller, id uuid.UUID, number int) (VersionView, error) {
	var out VersionView
	err := s.read(ctx, c.Workspace, func(sess db.Session) error {
		v, ok, err := versions().Get(ctx, sess, id, number)
		if err != nil {
			return err
		}
		if !ok {
			return ErrVersionNotFound
		}
		newest, err := versions().Number(ctx, sess, id)
		out.Version, out.Current = v, newest == number
		return err
	})
	if err != nil {
		return VersionView{}, err
	}
	out.Tools = applyTargets(toolsFromColumn(out.Spec.Tools), out.Spec.Approvals)
	out.Missing, err = s.missingFrom(ctx, c, out.Spec)
	return out, err
}

// missingFrom is what spec names that the workspace no longer has, or no
// longer has in a form the agent can use.
func (s *Service) missingFrom(ctx context.Context, c authn.Caller, spec domain.VersionSpec) ([]Missing, error) {
	ws := c.Workspace
	out := []Missing{}
	// gone tells a check's refusal of the thing itself from a failure to ask.
	// What the caller may not attach is still there: restoring refuses it.
	gone := func(err error) (bool, error) {
		var invalid *domain.InvalidError
		var denied *PermissionError
		switch {
		case err == nil, errors.As(err, &denied):
			return false, nil
		case errors.As(err, &invalid):
			return true, nil
		}
		return false, err
	}
	note := func(err error, m Missing) error {
		is, err := gone(err)
		if is {
			out = append(out, m)
		}
		return err
	}
	if spec.ModelID != nil && *spec.ModelID != "" {
		_, err := s.validateModelID(ctx, ws, spec.ModelID)
		if err := note(err, Missing{Kind: "model", ID: *spec.ModelID}); err != nil {
			return nil, err
		}
	}
	if spec.ClientID != nil {
		_, ok, err := s.runnerClient(ctx, ws, *spec.ClientID)
		if err != nil {
			return nil, err
		}
		if !ok {
			out = append(out, Missing{Kind: "client", ID: *spec.ClientID})
		}
	}
	tools := toolsFromColumn(spec.Tools)
	kinds, err := s.ToolKinds(ctx, ws, tools)
	if err != nil {
		return nil, err
	}
	for _, t := range tools {
		one := []domain.Tool{t}
		switch t.Type {
		case domain.ToolConnection:
			if _, ok := kinds[t.Name]; !ok && s.d.Attachable != nil {
				out = append(out, Missing{Kind: "connection", ID: t.Name})
			}
		case domain.ToolAgent:
			m := Missing{Kind: "agent", Name: t.Name}
			if t.Settings != nil {
				m.ID = str(t.Settings.AgentID)
			}
			if err := note(s.validateDelegates(ctx, ws, one, nil), m); err != nil {
				return nil, err
			}
		case domain.ToolTask:
			if err := note(s.validateTaskTools(ctx, ws, one), Missing{Kind: "task", ID: taskToolID(t), Name: t.Name}); err != nil {
				return nil, err
			}
		default:
			err := s.validateCodeNames(one)
			if err == nil {
				err = s.validateToolModels(ctx, ws, one)
			}
			if err == nil {
				err = validateToolFiles(one)
			}
			if err := note(err, Missing{Kind: "tool", ID: t.Name, Name: t.Name}); err != nil {
				return nil, err
			}
		}
	}
	err = s.read(ctx, ws, func(sess db.Session) error {
		for _, sk := range spec.Skills {
			id, err := uuid.Parse(sk.ID)
			if err != nil {
				return err
			}
			ok, err := store.Lookup{}.SkillExists(ctx, sess, id)
			if err != nil {
				return err
			}
			if !ok {
				out = append(out, Missing{Kind: "skill", ID: sk.ID, Name: sk.Name})
			}
		}
		return nil
	})
	return out, err
}

// RestoreVersion saves the agent as one of its versions had it, as a new
// version: the edit's own checks decide, so nothing comes back that the caller
// could not attach today. A tool held for approval now, or in that version,
// is held after.
func (s *Service) RestoreVersion(ctx context.Context, c authn.Caller, identifier string, number int, skipMissing bool) (View, error) {
	id, err := s.resolveNeeding(ctx, c, identifier, "edit")
	if err != nil {
		return View{}, err
	}
	v, err := s.version(ctx, c, id, number)
	if err != nil {
		return View{}, err
	}
	if len(v.Missing) > 0 && !skipMissing {
		return View{}, &VersionMissingError{Number: number, Missing: v.Missing}
	}
	targets, err := s.approvalTargets(ctx, c.Workspace, id)
	if err != nil {
		return View{}, err
	}
	now, ok, err := s.load(ctx, c.Workspace, id, false)
	if err != nil {
		return View{}, err
	}
	if !ok {
		return View{}, domain.ErrAgentNotFound
	}
	p, held, err := s.restorePatch(ctx, c.Workspace, now, v, targets)
	if err != nil {
		return View{}, err
	}
	ch := changeBy(c, domain.VersionRestore)
	ch.restoredFrom, ch.heldSkills = &number, held
	return s.update(ctx, c, id, p, ch)
}

func (s *Service) approvalTargets(ctx context.Context, ws scope.Workspace, id uuid.UUID) ([]string, error) {
	if s.d.Approvals == nil {
		return nil, nil
	}
	all, err := s.d.Approvals.Targets(ctx, ws, []string{id.String()})
	return all[id.String()], err
}

// restorePatch is the edit that makes the agent, now a, what v was, without what v is
// missing, and the version to hold each skill at: nil where v had the newest.
func (s *Service) restorePatch(ctx context.Context, ws scope.Workspace, a domain.Agent, v VersionView, approvals []string) (Patch, map[uuid.UUID]*string, error) {
	spec := v.Spec
	missing := func(kind, id, name string) bool {
		return slices.Contains(v.Missing, Missing{Kind: kind, ID: id, Name: name})
	}
	tools := []domain.Tool{}
	for _, t := range toolsFromColumn(spec.Tools) {
		kind, id, name := "tool", t.Name, t.Name
		switch t.Type {
		case domain.ToolConnection:
			kind, name = "connection", ""
		case domain.ToolAgent:
			kind, id = "agent", ""
			if t.Settings != nil {
				id = str(t.Settings.AgentID)
			}
		case domain.ToolTask:
			kind, id = "task", taskToolID(t)
		}
		if isContextTool(t) && (t.Settings == nil || t.Settings.Files == nil) {
			// Said outright: an edit that names no files keeps the ones the agent has now.
			t = withFiles(t, allFiles())
		}
		if !missing(kind, id, name) {
			tools = append(tools, t)
		}
	}
	targets := append(slices.Clone(approvals), spec.Approvals...)
	tools = applyTargets(tools, targets)
	for i, t := range tools {
		// A connection that offers every tool has no place for one tool's tick,
		// so one held tool holds the connection.
		one := func(target string) bool { return strings.HasPrefix(target, "tool:conn:"+t.Name+":") }
		if t.Type == domain.ToolConnection && t.Settings.Allowed == nil && slices.ContainsFunc(targets, one) {
			tools[i].Settings.RequiresUserConfirmation = ptr(true)
		}
	}
	agentType := spec.AgentType
	answerCheck := []byte(spec.AnswerCheck)
	p := Patch{
		Instruction: Set[string]{Set: true, Value: spec.Instruction}, Tools: &tools, AgentType: &agentType,
		Planning: Set[bool]{Set: true, Value: spec.Planning}, A2UIEnabled: Set[bool]{Set: true, Value: spec.A2UIEnabled},
		ReasoningEffort:    Set[string]{Set: true, Value: spec.ReasoningEffort},
		ReasoningMaxTokens: Set[int32]{Set: true, Value: spec.ReasoningMaxTokens},
		AnswerCheck:        Set[[]byte]{Set: true},
	}
	if s := string(answerCheck); s != "" && s != "null" {
		p.AnswerCheck.Value = &answerCheck
	}
	// What runs the agent goes back whole or stays as it is now.
	if !missing("model", str(spec.ModelID), "") && !missing("client", str(spec.ClientID), "") {
		p.ModelID = Set[string]{Set: true, Value: spec.ModelID}
		if str(spec.ClientID) != str(a.ClientID) {
			p.ClientID = Set[string]{Set: true, Value: spec.ClientID}
		}
	}
	skillIDs := []string{}
	held := map[uuid.UUID]*string{}
	err := s.read(ctx, ws, func(sess db.Session) error {
		for _, sk := range spec.Skills {
			if missing("skill", sk.ID, sk.Name) {
				continue
			}
			id, err := uuid.Parse(sk.ID)
			if err != nil {
				return err
			}
			skillIDs = append(skillIDs, sk.ID)
			held[id] = nil
			newest, ok, err := skills().LatestVersion(ctx, sess, id)
			if err != nil {
				return err
			}
			if ok && sk.VersionID != nil && newest.ID != *sk.VersionID {
				held[id] = sk.VersionID
			}
		}
		return nil
	})
	p.SkillIDs = &skillIDs
	return p, held, err
}
