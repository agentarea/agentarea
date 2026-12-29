import { AppTile } from "@/components/Tiles/AppTile";
import { readPinned } from "@/components/Tiles/pinned";
import { TILE_GRID, TILE_SPAN } from "@/components/Tiles/Tile";
import { WorkspaceScope } from "@/hooks/useWorkspaceNavigation";
import { tilesIn } from "@/lib/dashboard-tiles";
import { cn } from "@/lib/utils";
import type { Workspace } from "@/lib/workspaces";

/** What is pinned to the overview of several workspaces, each tile with whose it is. */
export async function PinnedTiles({
  workspaces,
  className,
}: {
  workspaces: Workspace[];
  className?: string;
}) {
  const tiles = (
    await Promise.all(
      workspaces.map((workspace) =>
        readPinned(workspace.slug).then(
          ({ mine, shared, apps }) => {
            const found = tilesIn("overview", shared, mine, apps);
            return [...found.shared, ...found.mine].map((tile) => ({
              tile,
              workspace,
            }));
          },
          (error: unknown) => {
            console.error(
              "Failed to read what is pinned",
              workspace.slug,
              error
            );
            return [];
          }
        )
      )
    )
  ).flat();
  if (tiles.length === 0) return null;
  return (
    <div className={cn(TILE_GRID, className)}>
      {tiles.map(
        ({ tile, workspace }) =>
          tile.kind !== "block" && (
            <div
              key={`${workspace.id}/${tile.key}`}
              className={TILE_SPAN[tile.size]}
            >
              <WorkspaceScope slug={workspace.slug}>
                <AppTile tile={tile} note={workspace.name} />
              </WorkspaceScope>
            </div>
          )
      )}
    </div>
  );
}
