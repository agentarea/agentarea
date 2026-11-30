package service

import (
	"context"
	"log/slog"
	"slices"
	"time"

	kauthz "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/store"
)

// MembershipRowStore is what MembershipRows reads and writes.
type MembershipRowStore interface {
	JoinedWorkspaceOwners(ctx context.Context, q db.Querier) ([]store.WorkspaceOwner, error)
	MembershipUserIDs(ctx context.Context, q db.Querier, workspaceID string) ([]string, error)
	AddMembership(ctx context.Context, q db.Querier, workspaceID, userID string, now time.Time) error
}

// MembershipRowsMigration is the graph migration 20261130_1200_membership_rows: a member the graph holds
// with no membership row, left by the order that granted the graph before writing the row, gets
// the row record() writes. Only workspaces someone joined through an invitation are read: anyone
// else the graph makes a member is the owner, through the workspace's seed. The owner gets no row,
// as none is written for a team workspace's owner, and neither does a member whose removal the
// relay has not finished: their graph membership is about to go. Running it again adds nothing,
// and with no such workspace (a fresh install) the graph is not opened.
func MembershipRowsMigration(st MembershipRowStore, now func() time.Time, log *slog.Logger) kauthz.GraphMigration {
	return kauthz.GraphMigration{
		ID:          "20261130_1200_membership_rows",
		Description: "graph members with no membership row get one",
		Apply: func(ctx context.Context, q db.Querier, graph kauthz.GraphProvider) error {
			return addMissingMembershipRows(ctx, q, graph, st, now, log)
		},
	}
}

func addMissingMembershipRows(ctx context.Context, q db.Querier, graph kauthz.GraphProvider, st MembershipRowStore, now func() time.Time, log *slog.Logger) error {
	workspaces, err := st.JoinedWorkspaceOwners(ctx, q)
	if err != nil || len(workspaces) == 0 {
		return err
	}
	g, err := graph(ctx)
	if err != nil {
		return err
	}
	var total int
	for _, w := range workspaces {
		added, err := addMissingRows(ctx, q, g, st, w, now())
		if err != nil {
			return err
		}
		if added > 0 {
			log.InfoContext(ctx, "Recorded membership rows for graph members without one", "workspace_id", w.ID, "count", added)
		}
		total += added
	}
	log.InfoContext(ctx, "Graph members without a membership row recorded", "count", total, "workspaces", len(workspaces))
	return nil
}

func addMissingRows(ctx context.Context, q db.Querier, g kauthz.Graph, st MembershipRowStore, w store.WorkspaceOwner, at time.Time) (int, error) {
	inGraph, err := kauthz.WorkspaceMemberIDs(ctx, g, w.ID)
	if err != nil {
		return 0, err
	}
	rows, err := st.MembershipUserIDs(ctx, q, w.ID)
	if err != nil {
		return 0, err
	}
	var added int
	for _, user := range inGraph {
		if user == w.OwnerUserID || slices.Contains(rows, user) {
			continue
		}
		leaving, err := events.PendingFor(ctx, q, w.ID, api.MembershipEndedEvent, user)
		if err != nil {
			return added, err
		}
		if leaving {
			continue
		}
		if err := st.AddMembership(ctx, q, w.ID, user, at); err != nil {
			return added, err
		}
		added++
	}
	return added, nil
}
