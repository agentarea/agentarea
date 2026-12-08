package service

import (
	"context"
	"log/slog"

	kauthz "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

// MemberRootAccessMigration is the graph migration 20261202_1100_member_root_access: every
// member the graph holds before a member could be admitted to selected folders reads the
// workspace's root project, so nobody who reached the whole workspace reaches it by folders
// once the gate starts telling the two apart. Only workspaces someone joined through an
// invitation are read: the owner is admitted by ownership. Running it again writes nothing,
// and with no such workspace the graph is not opened.
func MemberRootAccessMigration(st MembershipRowStore, log *slog.Logger) kauthz.GraphMigration {
	return kauthz.GraphMigration{
		ID:          "20261202_1100_member_root_access",
		Description: "every existing member reads the workspace's root project",
		Apply: func(ctx context.Context, q db.Querier, graph kauthz.GraphProvider) error {
			workspaces, err := st.JoinedWorkspaceOwners(ctx, q)
			if err != nil || len(workspaces) == 0 {
				return err
			}
			g, err := graph(ctx)
			if err != nil {
				return err
			}
			var written int
			for _, w := range workspaces {
				members, err := kauthz.WorkspaceMemberIDs(ctx, g, w.ID)
				if err != nil {
					return err
				}
				for _, user := range members {
					changed, err := kauthz.WriteIdempotent(ctx, g, kauthz.WorkspaceBaselineRole(w.ID, user))
					if err != nil {
						return err
					}
					if changed {
						written++
						log.InfoContext(ctx, "Member given read over the workspace root", "workspace_id", w.ID, "user_id", user)
					}
				}
			}
			log.InfoContext(ctx, "Existing members read their workspace root", "written", written, "workspaces", len(workspaces))
			return nil
		},
	}
}
