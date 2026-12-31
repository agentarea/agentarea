package service

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
)

// The platform agent is the one every workspace has: it answers a chat that
// names no agent, carries the platform's own toolsets, and is never archived.
// Its id is derived from the workspace, so it needs no column to be found and
// two concurrent first visits create one row, not two.
const (
	platformAgentName        = "AgentArea"
	platformAgentDescription = "The workspace's own assistant: it works with agents, tasks, connections, skills, triggers and files on this platform."
	platformAgentInstruction = "You are AgentArea, the assistant built into this workspace. Use the platform tools to " +
		"look things up and to act: agents, tasks and runs, connections, skills, triggers, streams, projects and files. " +
		"Do what the person asks directly; ask only when the request is ambiguous. Answer in the language the person writes in."
)

// platformAgentSpace names platform agent ids (UUIDv5 of the workspace id).
const platformAgentSpace = "7d6c2e0a-5b3f-4a8e-9c1d-2f4b6a8e0c13"

// ErrPlatformAgent refuses archiving the workspace's platform agent.
var ErrPlatformAgent = errors.New("the AgentArea agent is built into the workspace and cannot be archived; remove a member's access to it instead")

// PlatformAgentID is the id of the workspace's platform agent.
func PlatformAgentID(workspaceID string) string {
	return uuid.NewSHA1(uuid.MustParse(platformAgentSpace), []byte(workspaceID)).String()
}

// DefaultModels picks the model a new platform agent starts on (models module).
type DefaultModels interface {
	DefaultChatModel(ctx context.Context, ws scope.Workspace) (id string, found bool, err error)
}

// platformTools are every code toolset except the ones that need their own
// model settings (media and llm), so the agent can use the whole platform.
func (s *Service) platformTools() []domain.Tool {
	if s.d.CodeTools == nil {
		return nil
	}
	var out []domain.Tool
	for _, name := range s.d.CodeTools.Names() {
		if slices.Contains([]string{"agentarea/media", "agentarea/llm"}, name) {
			continue
		}
		out = append(out, domain.Tool{Type: domain.ToolCode, Name: name})
	}
	return out
}

// ensurePlatform creates the workspace's platform agent when an admin first
// lists agents. It reads and writes the workspace like a member editor, and
// every member may invoke it (Workspace#members); an admin who wants to keep
// a member from it removes that access, the agent itself stays.
func (s *Service) ensurePlatform(ctx context.Context, c authn.Caller) (domain.Agent, error) {
	ws := c.Workspace
	var modelID *string
	if dm, ok := s.d.Models.(DefaultModels); ok {
		id, found, err := dm.DefaultChatModel(ctx, ws)
		if err != nil {
			return domain.Agent{}, err
		}
		if found {
			modelID = &id
		}
	}
	raw, err := StoredJSON(s.platformTools())
	if err != nil {
		return domain.Agent{}, err
	}
	a := domain.Agent{
		ID: PlatformAgentID(ws.ID()), Name: platformAgentName, Status: domain.StatusActive,
		Description: ptr(platformAgentDescription), Instruction: ptr(platformAgentInstruction),
		ModelID: modelID, Tools: raw, AgentType: "stateless",
	}
	object := authz.ObjectRef(authz.TypeResource, a.ID)
	if err := s.write(ctx, ws, func(sess db.Session) error {
		if err := s.insertAgent(ctx, sess, c, &a, nil, nil, s.d.Now()); err != nil {
			return err
		}
		for _, t := range []authz.Tuple{
			{User: authz.ObjectRef(authz.TypeWorkspace, ws.ID()) + "#" + authz.RelMembers, Relation: authz.RelInvoker, Object: object},
			{User: authz.AgentSubject(a.ID), Relation: authz.RelWriter, Object: authz.RootProject(ws.ID())},
		} {
			if _, err := authz.WriteIdempotent(ctx, s.d.Graph, t); err != nil {
				return err
			}
		}
		return s.syncFiles(ctx, ws.ID(), a.ID, s.platformTools())
	}); err != nil {
		// A concurrent first visit created it: theirs stands.
		if existing, ok, lerr := s.load(ctx, ws, uuid.MustParse(a.ID), false); lerr == nil && ok {
			return existing, nil
		}
		return domain.Agent{}, err
	}
	a.CreatedBy, a.WorkspaceID = c.UserID, ws.ID()
	return a, nil
}

// withPlatform puts the platform agent first, creating it when the caller is
// a workspace admin and it does not exist yet. Anyone else sees it once it does.
func (s *Service) withPlatform(ctx context.Context, c authn.Caller, all []domain.Agent) ([]domain.Agent, error) {
	id := PlatformAgentID(c.Workspace.ID())
	i := slices.IndexFunc(all, func(a domain.Agent) bool { return a.ID == id })
	if i < 0 {
		if c.ActsAsAgent() || s.d.Admin == nil || s.d.Admin(ctx) != nil {
			return all, nil
		}
		a, err := s.ensurePlatform(ctx, c)
		if err != nil {
			return nil, err
		}
		return append([]domain.Agent{a}, all...), nil
	}
	if i == 0 {
		return all, nil
	}
	out := append([]domain.Agent{all[i]}, all[:i]...)
	return append(out, all[i+1:]...), nil
}

// markInvocable fills CanInvoke on each view.
func (s *Service) markInvocable(ctx context.Context, c authn.Caller, vs []View) error {
	if len(vs) == 0 {
		return nil
	}
	ids := make([]string, len(vs))
	for i := range vs {
		ids[i] = vs[i].Agent.ID
	}
	invocable, err := authz.AllowedOf(ctx, s.d.Graph, c.GraphSubject(), authz.CanInvoke, authz.TypeResource, ids)
	if err != nil {
		return err
	}
	for i := range vs {
		vs[i].CanInvoke = slices.Contains(invocable, vs[i].Agent.ID)
	}
	return nil
}
