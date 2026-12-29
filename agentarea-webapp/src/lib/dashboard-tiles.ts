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

/**
 * The platform's own tiles, each in the sizes it comes in: what the API takes
 * as the `ref` of a `block` pin, as "<block>/<size>".
 */
export const BLOCK_SIZES = {
  attention: ["small", "medium", "large"],
  agents: ["medium", "large"],
  spend: ["small", "medium"],
  schedule: ["small", "medium", "large"],
} as const satisfies Record<string, readonly TileSize[]>;

export type BlockName = keyof typeof BLOCK_SIZES;

/** What a dashboard shows until its person arranges it, around their own apps. */
const DEFAULT_TOP = ["attention/medium", "spend/medium"];
const DEFAULT_BOTTOM = ["agents/medium", "schedule/medium"];

export type DashboardTile = {
  /** The same tile has the same key, however it is pinned. */
  key: string;
  pin: SidebarPin;
  size: TileSize;
} & (
  | { kind: "block"; block: BlockName }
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

function blockPin(ref: string): SidebarPin {
  return { kind: "block", ref };
}

function blockTile(ref: string): DashboardTile | null {
  const [block, size] = ref.split("/") as [BlockName, TileSize];
  const sizes: readonly TileSize[] | undefined = Object.hasOwn(
    BLOCK_SIZES,
    block
  )
    ? BLOCK_SIZES[block]
    : undefined;
  if (!sizes?.includes(size)) return null;
  return {
    kind: "block",
    key: `block:${ref}`,
    pin: blockPin(ref),
    size,
    block,
  };
}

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

/** Everything there is to put on a dashboard: the platform's tiles, then each app's. */
export function allTiles(apps: readonly McpAppEntry[]): DashboardTile[] {
  const blocks = Object.entries(BLOCK_SIZES).flatMap(([block, sizes]) =>
    sizes.flatMap((size) => blockTile(`${block}/${size}`) ?? [])
  );
  return [...blocks, ...apps.flatMap(appTiles)];
}

/** What a pin shows on a dashboard; null for something that is gone. */
export function tileOf(
  pin: SidebarPin,
  apps: readonly McpAppEntry[]
): DashboardTile | null {
  if (pin.kind === "block") return blockTile(pin.ref);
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

/**
 * A person's pins, with a dashboard they have not arranged filled in: the
 * platform's tiles and one of each app they published themselves.
 */
export function withDashboard(
  mine: readonly SidebarPin[],
  apps: readonly McpAppEntry[],
  userId: string | null
): SidebarPin[] {
  if (mine.some((pin) => pinPlace(pin) === "dashboard")) return [...mine];
  const own = apps.filter(
    (app) => app.tiles?.length && userId && app.page?.authorId === userId
  );
  return [
    ...mine,
    ...placed(
      [
        ...DEFAULT_TOP.map(blockPin),
        ...own.map(appPin),
        ...DEFAULT_BOTTOM.map(blockPin),
      ],
      "dashboard"
    ),
  ];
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
