import type { SidebarPin } from "@/api/client/types.gen";
import type { McpAppEntry, PageApp } from "@/lib/apps/mcp/tools";

/** An app as a person pins it: its connection and its tool. */
export type PinnableApp = {
  instanceId: string;
  slug?: string | null;
  toolName: string;
  title?: string;
};

/** Where a pin is shown. */
export type PinPlace = NonNullable<SidebarPin["place"]>;

export const PIN_PLACES = ["sidebar", "dashboard", "overview"] as const;

/** Something pinned, with its name and link. */
export type PinnedItem = SidebarPin & { title: string; url: string };

export function pinPlace(pin: SidebarPin): PinPlace {
  return pin.place ?? "sidebar";
}

/** How the API names a pinned app: "<connection id>/<tool name>". */
export function appPin(app: PinnableApp): SidebarPin {
  return { kind: "app", ref: `${app.instanceId}/${app.toolName}` };
}

/** How the API names a pinned page: its path in the workspace files. */
export function pagePin(path: string): SidebarPin {
  return { kind: "page", ref: path };
}

export function isPagePath(path: string): boolean {
  return /[^/]\.html?$/i.test(path);
}

/** What a page is called: its file name without the extension. */
export function pageTitle(path: string): string {
  return (path.split("/").pop() ?? path).replace(/\.html?$/i, "");
}

/** Where a page opens on its own, without the file tree around it. */
export function pageUrl(path: string): string {
  return `/pages/${path.split("/").map(encodeURIComponent).join("/")}`;
}

export function samePin(a: SidebarPin, b: SidebarPin): boolean {
  return a.kind === b.kind && a.ref === b.ref && pinPlace(a) === pinPlace(b);
}

/** The pins of one place, what everyone sees first; nothing twice. */
export function pinsOf<T extends SidebarPin>(
  place: PinPlace,
  shared: readonly T[],
  mine: readonly T[]
): T[] {
  const all = [...shared, ...mine].filter((pin) => pinPlace(pin) === place);
  return all.filter(
    (pin, i) => all.findIndex((other) => samePin(other, pin)) === i
  );
}

/**
 * What a pinned app shows on a dashboard: its small view, or a screen of it
 * that was pinned by itself. Null for an app with neither: it goes as a name.
 */
export function tileOf(
  app: Pick<McpAppEntry, "resourceUri" | "standalone" | "page" | "tileUri">
): { uri: string; page: PageApp; tall: boolean } | null {
  const { page, tileUri } = app;
  if (!page) return null;
  if (tileUri) return { uri: tileUri, page, tall: false };
  return app.standalone ? null : { uri: app.resourceUri, page, tall: true };
}

/** Where an app opens on its own. */
export function appUrl({ instanceId, slug, toolName }: PinnableApp): string {
  return `/apps/${encodeURIComponent(slug || instanceId)}/${encodeURIComponent(toolName)}`;
}

/**
 * What is pinned, in the order it was pinned, without the apps that are gone.
 * A page that is gone stays: opening it says so, and it is unpinned there.
 */
export function pinnedItems(
  pins: readonly SidebarPin[],
  apps: readonly PinnableApp[]
): PinnedItem[] {
  const byRef = new Map(apps.map((app) => [appPin(app).ref, app]));
  return pins.flatMap((pin) => {
    if (pin.kind === "page") {
      return [{ ...pin, title: pageTitle(pin.ref), url: pageUrl(pin.ref) }];
    }
    const app = byRef.get(pin.ref);
    if (!app) return [];
    return [
      {
        ...pin,
        title: app.title || app.toolName,
        url: appUrl(app),
      },
    ];
  });
}

/** Pins `pin` at the end, or unpins it if it is pinned. */
export function togglePin(
  pins: readonly SidebarPin[],
  pin: SidebarPin
): SidebarPin[] {
  const kept = pins.filter((other) => !samePin(other, pin));
  const next = kept.length < pins.length ? kept : [...kept, pin];
  return next.map((each) => ({
    kind: each.kind,
    ref: each.ref,
    place: pinPlace(each),
  }));
}
