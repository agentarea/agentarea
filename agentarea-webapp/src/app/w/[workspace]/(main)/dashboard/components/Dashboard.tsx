import { getTranslations } from "next-intl/server";
import { AppWindow, LayoutGrid } from "lucide-react";
import { BoardSectionHeader } from "@/components/board";
import FormError from "@/components/FormError";
import { AppTile } from "@/components/Tiles/AppTile";
import { readPinned } from "@/components/Tiles/pinned";
import { TILE_GRID, TILE_SPAN } from "@/components/Tiles/Tile";
import { Button } from "@/components/ui/button";
import WorkspaceLink from "@/components/WorkspaceLink";
import { WorkspaceScope } from "@/hooks/useWorkspaceNavigation";
import { formatApiError } from "@/lib/api-errors";
import { tilesIn } from "@/lib/dashboard-tiles";
import { DashboardData } from "./DashboardData";

/**
 * One workspace at a glance: the platform's board, and under it the tiles of
 * apps the person or an administrator put there. `workspace` names it when the
 * page is not inside it (the all-workspaces page); its links then lead into
 * that workspace.
 */
export async function Dashboard({ workspace }: { workspace?: string } = {}) {
  const [t, { tiles, error }] = await Promise.all([
    getTranslations("DashboardPage"),
    readPinned(workspace).then(
      ({ shared, mine, apps }) => {
        const placed = tilesIn("dashboard", shared, mine, apps);
        return { tiles: [...placed.shared, ...placed.mine], error: null };
      },
      (reason: unknown) => {
        console.error("Failed to read the dashboard's tiles", reason);
        return { tiles: [], error: formatApiError(reason) };
      }
    ),
  ]);
  if (tiles.length === 0 && !error) {
    return <DashboardData workspace={workspace} />;
  }

  const section = (
    <section className="border-t border-dashed px-10 pb-8 pt-7 [border-color:var(--board-line)]">
      <BoardSectionHeader
        icon={<AppWindow />}
        color="hsl(var(--foreground))"
        title={t("apps")}
        className="mb-5"
        meta={
          <Button
            asChild
            variant="ghost"
            size="xs"
            className="text-muted-foreground"
          >
            <WorkspaceLink href="/dashboard?edit=1">
              <LayoutGrid />
              {t("edit")}
            </WorkspaceLink>
          </Button>
        }
      />
      {error && <FormError>{error}</FormError>}
      <div className={TILE_GRID}>
        {tiles.map((tile) => (
          <div key={tile.key} className={TILE_SPAN[tile.size]}>
            <AppTile tile={tile} />
          </div>
        ))}
      </div>
    </section>
  );
  return (
    <>
      <div className="lg:h-[720px]">
        <DashboardData workspace={workspace} />
      </div>
      {workspace ? (
        <WorkspaceScope slug={workspace}>{section}</WorkspaceScope>
      ) : (
        section
      )}
    </>
  );
}
