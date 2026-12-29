import type { SidebarPin } from "@/api/client/types.gen";
import type { McpAppEntry, PageApp, TileSize } from "@/lib/apps/mcp/tools";
import {
  appPin,
  appUrl,
  pagePin,
  pageTitle,
  pageUrl,
  pinPlace,
  type PinPlace,
} from "./sidebarPins";

export type DashboardTile = {
  /** The same tile has the same key, however it is pinned. */
  key: string;
  pin: SidebarPin;
  size: TileSize;
} & (
  | {
      kind: "app";
      app: McpAppEntry;
      title: string;
      url: string;
      /** What to draw; without it the tile is the app's name. */
      view?: { uri: string; page: PageApp };
    }
  | { kind: "page"; title: string; url: string }
);

/** The tiles an app offers. Its first one is what pinning the app itself shows. */
function appTiles(app: McpAppEntry): DashboardTile[] {
  const { page, tiles = [] } = app;
  if (!page) return [];
  return tiles.map((tile, i) => {
    const ref = `${app.instanceId}/${tile.name}`;
    return {
      kind: "app",
      key: `tile:${ref}`,
      pin: i === 0 ? appPin(app) : { kind: "tile", ref },
      size: tile.size,
      app,
      title: tile.title,
      url: appUrl({ ...app, toolName: tile.opens }),
      view: { uri: tile.resourceUri, page },
    };
  });
}

/** Every tile there is to put on a dashboard. */
export function allTiles(apps: readonly McpAppEntry[]): DashboardTile[] {
  return apps.flatMap(appTiles);
}

/** What a pin shows on a dashboard; null for something that is gone. */
export function tileOf(
  pin: SidebarPin,
  apps: readonly McpAppEntry[]
): DashboardTile | null {
  if (pin.kind === "page") {
    return {
      kind: "page",
      key: `page:${pin.ref}`,
      pin: pagePin(pin.ref),
      size: "small",
      title: pageTitle(pin.ref),
      url: pageUrl(pin.ref),
    };
  }
  if (pin.kind === "tile") {
    const key = `tile:${pin.ref}`;
    return apps.flatMap(appTiles).find((tile) => tile.key === key) ?? null;
  }
  const app = apps.find((each) => appPin(each).ref === pin.ref);
  if (!app) return null;
  const [first] = appTiles(app);
  if (first) return first;
  const screen = app.page && !app.standalone;
  return {
    kind: "app",
    key: `app:${pin.ref}`,
    pin: appPin(app),
    size: screen ? "large" : "small",
    app,
    title: app.title || app.toolName,
    url: appUrl(app),
    view:
      screen && app.page ? { uri: app.resourceUri, page: app.page } : undefined,
  };
}

/** `pins` in `place`, as the API keeps them. */
export function placed(
  pins: readonly SidebarPin[],
  place: PinPlace
): SidebarPin[] {
  return pins.map(({ kind, ref }) => ({ kind, ref, place }));
}

/** The tiles of one place, what everyone sees first; nothing twice. */
export function tilesIn(
  place: PinPlace,
  shared: readonly SidebarPin[],
  mine: readonly SidebarPin[],
  apps: readonly McpAppEntry[]
): { shared: DashboardTile[]; mine: DashboardTile[] } {
  const seen = new Set<string>();
  const pick = (pins: readonly SidebarPin[]) =>
    pins.flatMap((pin) => {
      const tile = pinPlace(pin) === place ? tileOf(pin, apps) : null;
      if (!tile || seen.has(tile.key)) return [];
      seen.add(tile.key);
      return [tile];
    });
  return { shared: pick(shared), mine: pick(mine) };
}

/** Which tiles a dashboard has, by key: everyone's, then the person's own. */
export type Arrangement = { shared: string[]; mine: string[] };

/** Puts `key` where `target` is; the ones between them close the gap. */
export function moveTile(
  arrangement: Arrangement,
  key: string,
  target: string
): Arrangement {
  const move = (keys: string[]) => {
    const from = keys.indexOf(key);
    const to = keys.indexOf(target);
    if (from < 0 || to < 0 || from === to) return keys;
    const next = keys.filter((each) => each !== key);
    next.splice(to, 0, key);
    return next;
  };
  return { shared: move(arrangement.shared), mine: move(arrangement.mine) };
}

/** Puts a tile last in one of the lists, or off the dashboard. */
export function putTile(
  arrangement: Arrangement,
  key: string,
  whose: keyof Arrangement | null
): Arrangement {
  const without = {
    shared: arrangement.shared.filter((each) => each !== key),
    mine: arrangement.mine.filter((each) => each !== key),
  };
  return whose ? { ...without, [whose]: [...without[whose], key] } : without;
}
