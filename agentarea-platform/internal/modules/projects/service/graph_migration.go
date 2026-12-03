package service

import (
	"context"
	"log/slog"

	kauthz "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/domain"
)

// FolderStore is what the folder migration reads.
type FolderStore interface {
	AllForGraph(ctx context.Context, q db.Querier) ([]domain.GraphProject, error)
}

// FolderObjectsMigration is the graph migration 20261202_1200_folder_objects:
// every project becomes an object of the graph, in its workspace, under its
// parent (or the workspace's root), with its creator holding it while they are
// still a member. A creator who left gets nothing. Running it again writes
// nothing new, and with no project (a fresh install) the graph is not opened.
func FolderObjectsMigration(st FolderStore, log *slog.Logger) kauthz.GraphMigration {
	return kauthz.GraphMigration{
		ID:          "20261202_1200_folder_objects",
		Description: "projects become objects of the graph",
		Apply: func(ctx context.Context, q db.Querier, graph kauthz.GraphProvider) error {
			projects, err := st.AllForGraph(ctx, q)
			if err != nil || len(projects) == 0 {
				return err
			}
			g, err := graph(ctx)
			if err != nil {
				return err
			}
			members := map[string]map[string]bool{}
			var seeded, withoutCreator int
			for _, p := range projects {
				if _, ok := members[p.WorkspaceID]; !ok {
					ids, err := kauthz.WorkspaceMemberIDs(ctx, g, p.WorkspaceID)
					if err != nil {
						return err
					}
					set := make(map[string]bool, len(ids))
					for _, id := range ids {
						set[id] = true
					}
					members[p.WorkspaceID] = set
				}
				seed := kauthz.ProjectSeed(p.ID, p.WorkspaceID, p.ParentID, kauthz.UserSubject(p.CreatedBy))
				if !members[p.WorkspaceID][p.CreatedBy] {
					seed = seed[:2]
					withoutCreator++
				}
				for _, t := range seed {
					if _, err := kauthz.WriteIdempotent(ctx, g, t); err != nil {
						return err
					}
				}
				seeded++
			}
			log.InfoContext(ctx, "Projects recorded in the graph", "projects", seeded, "without_creator", withoutCreator)
			return nil
		},
	}
}
