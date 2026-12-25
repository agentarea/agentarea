import type { SidebarPin } from "@/api/client/types.gen";

/** An app as a person pins it: its connection and its tool. */
export type PinnableApp = {
  instanceId: string;
  toolName: string;
  title?: string;
};

/** Something pinned, as the sidebar draws it. */
export type PinnedItem = SidebarPin & { title: string; url: string };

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
  return a.kind === b.kind && a.ref === b.ref;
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
        url: `/apps/${encodeURIComponent(app.instanceId)}/${encodeURIComponent(app.toolName)}`,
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
  const bare = kept.map(({ kind, ref }) => ({ kind, ref }));
  return kept.length < pins.length ? bare : [...bare, pin];
}
