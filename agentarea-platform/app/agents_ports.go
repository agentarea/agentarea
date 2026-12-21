package app

import (
	"context"
	"errors"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	kscope "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	agentsdomain "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
	agentsservice "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/service"
	connectionsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// agentLoans is connections' binding and loans as agents asks for them; an
// MCP name that binds to no one connection is agents' invalid_mcp_tool.
type agentLoans struct{ l connectionsapi.Loans }

var _ agentsservice.Connections = agentLoans{}

func newAgentLoans(l connectionsapi.Loans) agentsservice.Connections {
	if l == nil {
		return nil
	}
	return agentLoans{l: l}
}

func (a agentLoans) BindName(ctx context.Context, c authn.Caller, name string, refuseUnbound bool) (string, error) {
	id, err := a.l.BindName(ctx, c, name, refuseUnbound)
	var ne *connectionsapi.MCPNameError
	if errors.As(err, &ne) {
		return "", &agentsdomain.InvalidError{Code: agentsdomain.CodeInvalidMCPTool, Detail: ne.Detail}
	}
	return id, err
}

func (a agentLoans) Lend(ctx context.Context, connectionID, agentID string) error {
	return a.l.Lend(ctx, connectionID, agentID)
}

func (a agentLoans) Withdraw(ctx context.Context, connectionID, agentID string) error {
	return a.l.Withdraw(ctx, connectionID, agentID)
}

// clientMachines is dataplanes' machines as binding a client to one reads them.
type clientMachines struct{ m dataplanesapi.Identities }

func (c clientMachines) Machine(ctx context.Context, ws kscope.Workspace, id string) (agentsservice.ClientMachine, bool, error) {
	m, found, err := c.m.Machine(ctx, ws.ID(), id)
	return agentsservice.ClientMachine{Revoked: m.Revoked, Harness: m.Has(dataplanesapi.RoleHarness)}, found, err
}

// lateWalletCredentials is wallet's, built after agents.
type lateWalletCredentials struct{ m *moduleSet }

func (l lateWalletCredentials) DeleteCredentials(ctx context.Context, s db.Session, userID, agentID string) error {
	return l.m.wallet.AgentCredentials().DeleteCredentials(ctx, s, userID, agentID)
}
