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
import { tileOf, withDashboard } from "@/lib/dashboard-tiles";
import { getAuthContext } from "@/lib/getAuthContext";
import {
  pinnedItems,
  pinPlace,
  pinsOf,
  togglePin,
  type PinnedItem,
} from "@/lib/sidebarPins";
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
  const [mine, shared, instances, viewer, { userId }] = await Promise.all([
    listMyPins(),
    listWorkspacePins(),
    listMCPServerInstances(),
    getViewerCapabilities(),
    getAuthContext(),
  ]);
  const error = mine.error ?? shared.error ?? instances.error;
  if (error) return { data: null, error };
  const apps = mcpAppEntries(instances.data ?? []);
  const own = mine.data?.pins ?? [];
  const everyones = shared.data?.pins ?? [];
  return {
    data: {
      mine: withDashboard(own, apps, userId),
      shared: everyones,
      sidebar: pinsOf(
        "sidebar",
        pinnedItems(everyones, apps),
        pinnedItems(own, apps)
      ),
      canShare: viewer.canAdminister,
    },
  };
}

/** Pins `pin`, or unpins it if it is pinned: for the caller, or for every member. */
export async function togglePinAction(
  whose: "mine" | "shared",
  pin: SidebarPin
): Promise<{ error?: unknown }> {
  if (whose === "shared") {
    const { data, error } = await listWorkspacePins();
    if (!data) return { error };
    return { error: (await setWorkspacePins(togglePin(data.pins, pin))).error };
  }
  const [mine, instances, { userId }] = await Promise.all([
    listMyPins(),
    listMCPServerInstances(),
    getAuthContext(),
  ]);
  if (!mine.data || !instances.data) {
    return { error: mine.error ?? instances.error };
  }
  const apps = mcpAppEntries(instances.data);
  // An app gone for the caller leaves their own pins, never everyone's: others
  // may still reach it.
  const own = mine.data.pins.filter((each) => tileOf(each, apps));
  const pins =
    pinPlace(pin) === "dashboard" ? withDashboard(own, apps, userId) : own;
  return { error: (await setMyPins(togglePin(pins, pin))).error };
}
