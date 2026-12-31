package agents

import (
	"context"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/service"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// AgentTools is what connections reads of agents' saved tools.
func (m *Module) AgentTools() api.AgentTools { return service.AgentTools{DB: m.d.DB} }

// ClientBundles is what connections reads of clients; nil without a full graph.
// connections takes it before Use, so it reads the skill ports at call time.
func (m *Module) ClientBundles() api.ClientBundles {
	if m.svc == nil {
		return nil
	}
	return lateClientBundles{m: m}
}

type lateClientBundles struct{ m *Module }

func (l lateClientBundles) Locate(ctx context.Context, clientID string, workspaces []string) (string, bool, error) {
	return service.ClientBundles{Skills: l.m.skills()}.Locate(ctx, clientID, workspaces)
}

func (l lateClientBundles) Bundle(ctx context.Context, ws scope.Workspace, userID, clientID string) (api.ClientBundle, bool, error) {
	return service.ClientBundles{Skills: l.m.skills()}.Bundle(ctx, ws, userID, clientID)
}

func (l lateClientBundles) SkillFiles(ctx context.Context, ws scope.Workspace, skillID string, ttl time.Duration) ([]api.SkillFileURL, error) {
	return service.ClientBundles{Skills: l.m.skills()}.SkillFiles(ctx, ws, skillID, ttl)
}

func (l lateClientBundles) AgentSkills(ctx context.Context, ws scope.Workspace, agentID string) ([]runsapi.Skill, error) {
	return service.ClientBundles{Skills: l.m.skills()}.AgentSkills(ctx, ws, agentID)
}

func (l lateClientBundles) AgentSkillMD(ctx context.Context, ws scope.Workspace, skill runsapi.Skill) (string, error) {
	return service.ClientBundles{Skills: l.m.skills()}.AgentSkillMD(ctx, ws, skill)
}
