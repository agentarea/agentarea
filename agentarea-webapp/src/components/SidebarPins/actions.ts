"use server";

import { listMCPServerInstances, listMyPins, setMyPins } from "@/lib/api";
import { mcpAppEntries } from "@/lib/apps/mcp/tools";
import { pinnedApps, type PinnedApp } from "@/lib/sidebarPins";

/** The caller's pinned apps that still exist, named as the Apps page names them. */
export async function getSidebarPinsAction(): Promise<{
  data: PinnedApp[] | null;
  error?: unknown;
}> {
  const [pins, instances] = await Promise.all([
    listMyPins(),
    listMCPServerInstances(),
  ]);
  if (pins.error || instances.error) {
    return { data: null, error: pins.error ?? instances.error };
  }
  const refs = (pins.data?.pins ?? []).map((p) => p.ref);
  return { data: pinnedApps(refs, mcpAppEntries(instances.data ?? [])) };
}

/** Keeps exactly these apps pinned, in this order. */
export async function setSidebarPinsAction(refs: string[]) {
  const { error } = await setMyPins(refs);
  return { error };
}
