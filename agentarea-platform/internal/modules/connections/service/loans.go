package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/store"
)

// NamedStore reads connections by name (store.Lookup).
type NamedStore interface {
	ConnectionsNamed(ctx context.Context, s db.Session, name, kind string) ([]store.NamedInstance, error)
	CreatedBy(ctx context.Context, s db.Session, userID string, before time.Time) ([]string, error)
}

// LoanGraph reads and writes the loan tuples.
type LoanGraph interface {
	authz.Reader
	authz.Writer
}

// Loans implements api.Loans over the read pool and the graph.
type Loans struct {
	DB    db.Database
	Store NamedStore
	Graph LoanGraph
}

var _ api.Loans = Loans{}

// BindName is the name half of AgentService._bind_mcp_tools. A name is
// matched against connections of kind only, so an entry a request names as
// an API connection never binds to an MCP server (ADR-0071).
func (l Loans) BindName(ctx context.Context, c authn.Caller, name, kind string, refuseUnbound bool) (string, error) {
	s, release, err := l.DB.Read(ctx, c.Workspace)
	if err != nil {
		return "", err
	}
	matches, err := l.Store.ConnectionsNamed(ctx, s, name, kind)
	release()
	if err != nil || len(matches) == 0 {
		return "", err
	}
	m := matches[0]
	if len(matches) == 1 && ((m.ManagedBy != nil && *m.ManagedBy == domain.ManagedByPlatform) || m.CreatedBy == c.UserID) {
		return m.ID.String(), nil
	}
	if !refuseUnbound {
		return "", nil
	}
	label := map[string]string{api.KindMCP: "MCP connection", api.KindOpenAPI: "API connection"}[kind]
	if label == "" {
		label = "connection"
	}
	reason := fmt.Sprintf("the %s named '%s' was added by someone else", label, name)
	if len(matches) > 1 {
		reason = fmt.Sprintf("%d %ss here are named '%s'", len(matches), label, name)
	}
	return "", &api.MCPNameError{Detail: reason + "; name the one to use by its id."}
}

// Lend is lend_connection.
func (l Loans) Lend(ctx context.Context, connectionID, agentID string) error {
	return authz.LendConnection(ctx, l.Graph, connectionID, agentID)
}

// Withdraw is withdraw_connection.
func (l Loans) Withdraw(ctx context.Context, connectionID, agentID string) error {
	return authz.WithdrawConnection(ctx, l.Graph, connectionID, agentID)
}

// LentOf is the agents each personal connection userID added to s's workspace at or before
// before is lent to, by connection; a personal connection lent to no agent is left out.
func (l Loans) LentOf(ctx context.Context, s db.Session, userID string, before time.Time) (map[string][]string, error) {
	ids, err := l.Store.CreatedBy(ctx, s, userID, before)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	personal, err := authz.PersonalConnectionIDs(ctx, l.Graph, ids)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, id := range ids {
		if _, ok := personal[id]; !ok {
			continue
		}
		tuples, err := l.Graph.Read(ctx, authz.Query{Type: authz.TypeResource, ID: id, Relation: authz.RelConnectionUser})
		if err != nil {
			return nil, err
		}
		var agents []string
		for _, t := range tuples {
			if agent, ok := strings.CutPrefix(t.User, authz.TypeAgent+":"); ok && !slices.Contains(agents, agent) {
				agents = append(agents, agent)
			}
		}
		if len(agents) > 0 {
			out[id] = agents
		}
	}
	return out, nil
}

// LentConnections is how many personal connections userID added to ws are lent to an agent.
func (l Loans) LentConnections(ctx context.Context, ws scope.Workspace, userID string) (int, error) {
	s, release, err := l.DB.Read(ctx, ws)
	if err != nil {
		return 0, err
	}
	defer release()
	lent, err := l.LentOf(ctx, s, userID, time.Now())
	return len(lent), err
}

// WithdrawAllOf takes back every loan of a personal connection userID added to s's workspace at
// or before before: an agent calling through one is then refused as not lent. Run again, it finds
// nothing to withdraw.
func (l Loans) WithdrawAllOf(ctx context.Context, s db.Session, userID string, before time.Time) (int, error) {
	lent, err := l.LentOf(ctx, s, userID, before)
	if err != nil {
		return 0, err
	}
	n := 0
	for id, agents := range lent {
		for _, agent := range agents {
			if err := l.Withdraw(ctx, id, agent); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}
