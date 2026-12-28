package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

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
	ConnectionsNamed(ctx context.Context, s db.Session, name string) ([]store.NamedInstance, error)
	CreatedBy(ctx context.Context, s db.Session, userID string, before time.Time) ([]string, error)
	ConnectionRefs(ctx context.Context, s db.Session, ids []uuid.UUID) (map[uuid.UUID]store.ConnectionRef, error)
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

// BindName is the name half of AgentService._bind_mcp_tools: a name is
// matched against connections of either kind (ADR-0071).
func (l Loans) BindName(ctx context.Context, c authn.Caller, name string, refuseUnbound bool) (string, error) {
	s, release, err := l.DB.Read(ctx, c.Workspace)
	if err != nil {
		return "", err
	}
	matches, err := l.Store.ConnectionsNamed(ctx, s, name)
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
	reason := fmt.Sprintf("the connection named '%s' was added by someone else", name)
	if len(matches) > 1 {
		reason = fmt.Sprintf("%d connections here are named '%s'", len(matches), name)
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

// WithdrawFrom takes back every connection of s's workspace lent to userID, who left it: were they
// admitted again, they would come back to connections nobody lent them anew.
func (l Loans) WithdrawFrom(ctx context.Context, s db.Session, userID string) (int, error) {
	tuples, err := l.Graph.Read(ctx, authz.Query{Type: authz.TypeResource, Relation: authz.RelConnectionUser, User: authz.UserSubject(userID)})
	if err != nil || len(tuples) == 0 {
		return 0, err
	}
	ids := make([]uuid.UUID, 0, len(tuples))
	for _, t := range tuples {
		id, err := uuid.Parse(t.ObjectID())
		if err != nil {
			return 0, fmt.Errorf("connection_user on %s: %w", t.Object, err)
		}
		ids = append(ids, id)
	}
	here, err := l.Store.ConnectionRefs(ctx, s, ids)
	if err != nil {
		return 0, err
	}
	n := 0
	for id := range here {
		if _, err := authz.DeleteIdempotent(ctx, l.Graph, authz.PersonLoan(id.String(), userID)); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
