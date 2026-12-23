package service

import (
	"context"
	"log/slog"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/store"
)

// localDelegates are the agents agentID's tools hand work to, as a run reads
// them: an agent entry with an agent_id and no a2a_url, and the agent of a
// saved task's entry. The agent itself is
// left out: it invokes itself already (authz.AgentEnrollment).
func localDelegates(agentID string, tools []domain.Tool) map[string]bool {
	out := map[string]bool{}
	for _, t := range tools {
		if (t.Type != domain.ToolAgent && t.Type != domain.ToolTask) || t.Settings == nil || t.Settings.AgentID == nil || *t.Settings.AgentID == "" {
			continue
		}
		if t.Settings.A2AURL != nil && *t.Settings.A2AURL != "" {
			continue
		}
		if id := *t.Settings.AgentID; id != agentID {
			out[id] = true
		}
	}
	return out
}

// requireDelegates refuses a delegate newly configured on agentID that the
// caller may not run: the delegate lets the agent run it, a right only someone
// who holds it may pass on (ADR-0046).
func (s *Service) requireDelegates(ctx context.Context, c authn.Caller, agentID string, tools, previous []domain.Tool) error {
	had := localDelegates(agentID, previous)
	for _, id := range sortedKeys(localDelegates(agentID, tools)) {
		if had[id] {
			continue
		}
		ok, err := s.d.Graph.Check(ctx, c.GraphSubject(), authz.CanInvoke, authz.TypeResource, id)
		if err != nil {
			return err
		}
		if !ok {
			return &PermissionError{Msg: "You may not run agent " + id + ", so you cannot make it a delegate or give another agent its saved task."}
		}
	}
	return nil
}

// syncDelegates lets agentID invoke exactly the delegates of tools: each is
// granted, again where it already is, and each only previous had is withdrawn.
func (s *Service) syncDelegates(ctx context.Context, agentID string, tools, previous []domain.Tool) error {
	now := localDelegates(agentID, tools)
	for _, id := range sortedKeys(now) {
		if _, err := authz.WriteIdempotent(ctx, s.d.Graph, authz.DelegateGrant(agentID, id)); err != nil {
			return err
		}
	}
	for _, id := range sortedKeys(localDelegates(agentID, previous)) {
		if now[id] {
			continue
		}
		if _, err := authz.DeleteIdempotent(ctx, s.d.Graph, authz.DelegateGrant(agentID, id)); err != nil {
			return err
		}
	}
	return nil
}

// DelegateStore is what the delegate migration reads.
type DelegateStore interface {
	AllForGraph(ctx context.Context, q db.Querier) ([]store.GraphAgent, error)
}

// DelegateInvokersMigration is the graph migration 20261215_1200_delegate_invokers:
// every agent may invoke the agents of its workspace its tools already delegate
// to, which a delegation asks the graph from this release on (ADR-0046). A
// delegate that is no agent of the delegator's workspace gets nothing. Running
// it again writes nothing new, and with no delegate the graph is not opened.
func DelegateInvokersMigration(st DelegateStore, log *slog.Logger) authz.GraphMigration {
	return authz.GraphMigration{
		ID:          "20261215_1200_delegate_invokers",
		Description: "agents may invoke the delegates their tools name",
		Apply: func(ctx context.Context, q db.Querier, graph authz.GraphProvider) error {
			agents, err := st.AllForGraph(ctx, q)
			if err != nil {
				return err
			}
			workspaceOf := make(map[string]string, len(agents))
			for _, a := range agents {
				workspaceOf[a.ID] = a.WorkspaceID
			}
			var grants []authz.Tuple
			skipped := 0
			for _, a := range agents {
				for _, id := range sortedKeys(localDelegates(a.ID, toolsFromColumn(a.Tools))) {
					if workspaceOf[id] != a.WorkspaceID {
						skipped++
						log.WarnContext(ctx, "Delegate is no agent of its delegator's workspace; not granted", "agent_id", a.ID, "delegate_id", id)
						continue
					}
					grants = append(grants, authz.DelegateGrant(a.ID, id))
				}
			}
			if len(grants) == 0 {
				return nil
			}
			g, err := graph(ctx)
			if err != nil {
				return err
			}
			written := 0
			for _, t := range grants {
				changed, err := authz.WriteIdempotent(ctx, g, t)
				if err != nil {
					return err
				}
				if changed {
					written++
				}
			}
			log.InfoContext(ctx, "Agents may invoke their delegates", "delegates", len(grants), "written", written, "skipped", skipped)
			return nil
		},
	}
}
