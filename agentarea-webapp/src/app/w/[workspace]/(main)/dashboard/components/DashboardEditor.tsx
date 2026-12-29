import { getTranslations } from "next-intl/server";
import { AppTile } from "@/components/Tiles/AppTile";
import { readPinned } from "@/components/Tiles/pinned";
import { allTiles, tilesIn } from "@/lib/dashboard-tiles";
import { getViewerCapabilities } from "@/lib/workspace-context";
import { TileEditor, type EditorTile } from "./TileEditor";

/** Every tile there is, to add to the dashboard, take off and move. */
export async function DashboardEditor() {
  const [{ shared, mine, apps }, t, { canAdminister }] = await Promise.all([
    readPinned(),
    getTranslations("AppsPage"),
    getViewerCapabilities(),
  ]);
  const placed = tilesIn("dashboard", shared, mine, apps);
  const onBoard = [...placed.shared, ...placed.mine];
  const keys = new Set(onBoard.map((tile) => tile.key));
  const tiles = [
    ...onBoard,
    ...allTiles(apps).filter((tile) => !keys.has(tile.key)),
  ].map((tile): EditorTile => {
    const app = tile.kind === "app" ? tile.app : null;
    return {
      key: tile.key,
      pin: tile.pin,
      size: tile.size,
      title: tile.title,
      group: { id: app?.instanceId ?? "", name: app?.instanceName ?? "" },
      changePrompt: app?.builtFromFiles
        ? t("changeTilePrompt", {
            name: app.instanceName,
            id: app.instanceId,
            tile: tile.title,
          })
        : null,
      node: <AppTile tile={tile} />,
    };
  });
  return (
    <TileEditor
      tiles={tiles}
      placed={{
        shared: placed.shared.map((tile) => tile.key),
        mine: placed.mine.map((tile) => tile.key),
      }}
      canShare={canAdminister}
    />
  );
}
