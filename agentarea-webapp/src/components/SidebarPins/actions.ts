"use server";

import type { SidebarPin } from "@/api/client/types.gen";
import { listMCPServerInstances, listMyPins, setMyPins } from "@/lib/api";
import { mcpAppEntries } from "@/lib/apps/mcp/tools";
import { pinnedItems, type PinnedItem } from "@/lib/sidebarPins";

/** What the caller pinned; an app is named as the Apps page names it. */
export async function getSidebarPinsAction(): Promise<{
  data: PinnedItem[] | null;
  error?: unknown;
}> {
  const [pins, instances] = await Promise.all([
    listMyPins(),
    listMCPServerInstances(),
  ]);
  if (pins.error || instances.error) {
    return { data: null, error: pins.error ?? instances.error };
  }
  return {
    data: pinnedItems(
      pins.data?.pins ?? [],
      mcpAppEntries(instances.data ?? [])
    ),
  };
}

/** Keeps exactly these pinned, in this order. */
export async function setSidebarPinsAction(pins: SidebarPin[]) {
  const { error } = await setMyPins(pins);
  return { error };
}
