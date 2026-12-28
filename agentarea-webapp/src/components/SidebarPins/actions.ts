"use server";

import type { SidebarPin } from "@/api/client/types.gen";
import {
  listMCPServerInstances,
  listMyPins,
  listWorkspacePins,
  setMyPins,
  setWorkspacePins,
} from "@/lib/api";
import { mcpAppEntries } from "@/lib/apps/mcp/tools";
import { pinnedItems, pinsOf, type PinnedItem } from "@/lib/sidebarPins";
import { getViewerCapabilities } from "@/lib/workspace-context";

export type WorkspacePins = {
  mine: SidebarPin[];
  /** What the administrators pinned for every member. */
  shared: SidebarPin[];
  /** What the sidebar shows of both. */
  sidebar: PinnedItem[];
  canShare: boolean;
};

/** What is pinned for the caller; an app is named as the Apps page names it. */
export async function getPinsAction(): Promise<{
  data: WorkspacePins | null;
  error?: unknown;
}> {
  const [mine, shared, instances, viewer] = await Promise.all([
    listMyPins(),
    listWorkspacePins(),
    listMCPServerInstances(),
    getViewerCapabilities(),
  ]);
  const error = mine.error ?? shared.error ?? instances.error;
  if (error) return { data: null, error };
  const apps = mcpAppEntries(instances.data ?? []);
  // An app gone for the caller leaves their own pins, never everyone's:
  // others may still reach it.
  const own = pinnedItems(mine.data?.pins ?? [], apps);
  const everyones = shared.data?.pins ?? [];
  return {
    data: {
      mine: own,
      shared: everyones,
      sidebar: pinsOf("sidebar", pinnedItems(everyones, apps), own),
      canShare: viewer.canAdminister,
    },
  };
}

/** Keeps exactly these pinned, in this order: for the caller, or for every member. */
export async function setPinsAction(
  whose: "mine" | "shared",
  pins: SidebarPin[]
) {
  const { error } = await (whose === "mine" ? setMyPins : setWorkspacePins)(
    pins
  );
  return { error };
}
