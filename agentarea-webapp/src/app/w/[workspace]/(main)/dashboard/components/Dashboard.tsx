import { Suspense } from "react";
import { getTranslations } from "next-intl/server";
import FormError from "@/components/FormError";
import { AppTile } from "@/components/Tiles/AppTile";
import { readPinned } from "@/components/Tiles/pinned";
import { TILE_GRID, TILE_SPAN, TileSkeleton } from "@/components/Tiles/Tile";
import { WorkspaceScope } from "@/hooks/useWorkspaceNavigation";
import { getDashboard, getPricingCurrency } from "@/lib/api-dashboard";
import { apiErrorMessage } from "@/lib/api-errors";
import {
  allTiles,
  tilesIn,
  withDashboard,
  type DashboardTile,
} from "@/lib/dashboard-tiles";
import { getAuthContext } from "@/lib/getAuthContext";
import { getViewerCapabilities } from "@/lib/workspace-context";
import { BlockBody, BlockTile } from "./blocks";
import { TileEditor, type EditorTile } from "./TileEditor";

/** What the blocks show; asked once, however many of them there are. */
async function readBlocks(workspace?: string) {
  const [result, pricing] = await Promise.all([
    getDashboard(workspace).catch((e: unknown) => ({
      data: undefined,
      error: e,
      status: undefined,
    })),
    getPricingCurrency(),
  ]);
  if (!result.data) console.error("Failed to load dashboard", result.error);
  return { result, currency: pricing.ok ? pricing.currency : null };
}

async function Block({
  tile,
  blocks,
}: {
  tile: Extract<DashboardTile, { kind: "block" }>;
  blocks: ReturnType<typeof readBlocks>;
}) {
  const [{ result, currency }, t] = await Promise.all([
    blocks,
    getTranslations("DashboardPage"),
  ]);
  if (!result.data) {
    return (
      <FormError className="m-3 w-auto">
        {apiErrorMessage(result, t("couldntLoadTitle"))}
      </FormError>
    );
  }
  return (
    <BlockBody
      block={tile.block}
      size={tile.size}
      data={result.data}
      currency={currency}
    />
  );
}

/**
 * One workspace at a glance, as the person arranged it: tiles of apps and of
 * the platform itself. `workspace` names it when the page is not inside it
 * (the all-workspaces page); its links then lead into that workspace.
 */
export async function Dashboard({
  workspace,
  editing = false,
}: {
  workspace?: string;
  /** Every tile there is, to add, take off and move. */
  editing?: boolean;
}) {
  const [pinned, { userId }] = await Promise.all([
    readPinned(workspace),
    getAuthContext(),
  ]);
  const { shared, apps } = pinned;
  const mine = withDashboard(pinned.mine, apps, userId);
  const board = tilesIn("dashboard", shared, mine, apps);
  const placed = [...board.shared, ...board.mine];

  const blocks = readBlocks(workspace);
  const draw = (tile: DashboardTile) =>
    tile.kind === "block" ? (
      <BlockTile block={tile.block}>
        <Suspense fallback={<TileSkeleton />}>
          <Block tile={tile} blocks={blocks} />
        </Suspense>
      </BlockTile>
    ) : (
      <AppTile tile={tile} />
    );

  if (editing) {
    const [t, ta, { canAdminister }] = await Promise.all([
      getTranslations("DashboardPage"),
      getTranslations("AppsPage"),
      getViewerCapabilities(),
    ]);
    const keys = new Set(placed.map((tile) => tile.key));
    const tiles = [
      ...placed,
      ...allTiles(apps).filter((tile) => !keys.has(tile.key)),
    ].map((tile): EditorTile => {
      const app = tile.kind === "app" ? tile.app : null;
      return {
        key: tile.key,
        pin: tile.pin,
        size: tile.size,
        title: tile.kind === "block" ? t(`tile.${tile.block}`) : tile.title,
        group: app
          ? { id: app.instanceId, name: app.instanceName }
          : { id: "", name: "AgentArea" },
        changePrompt: app?.builtFromFiles
          ? ta("changeTilePrompt", {
              name: app.instanceName,
              id: app.instanceId,
              tile: tile.kind === "app" ? tile.title : "",
            })
          : null,
        node: draw(tile),
      };
    });
    return (
      <TileEditor
        tiles={tiles}
        placed={{
          shared: board.shared.map((tile) => tile.key),
          mine: board.mine.map((tile) => tile.key),
        }}
        canShare={canAdminister}
      />
    );
  }

  const grid = (
    <div className={TILE_GRID}>
      {placed.map((tile) => (
        <div key={tile.key} className={TILE_SPAN[tile.size]}>
          {draw(tile)}
        </div>
      ))}
    </div>
  );
  return workspace ? (
    <WorkspaceScope slug={workspace}>{grid}</WorkspaceScope>
  ) : (
    grid
  );
}
