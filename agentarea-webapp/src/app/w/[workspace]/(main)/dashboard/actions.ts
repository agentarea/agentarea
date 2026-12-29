"use server";

import type { SidebarPin } from "@/api/client/types.gen";
import {
  listMyPins,
  listWorkspacePins,
  setMyPins,
  setWorkspacePins,
} from "@/lib/api";
import { placed } from "@/lib/dashboard-tiles";
import { pinPlace } from "@/lib/sidebarPins";

/** Keeps exactly these tiles on the dashboard, in this order; other places stay as they are. */
export async function arrangeDashboardAction({
  mine,
  shared,
}: {
  mine: SidebarPin[];
  /** Null leaves what every member sees as it is. */
  shared: SidebarPin[] | null;
}): Promise<{ error?: unknown }> {
  const elsewhere = (pins: SidebarPin[]) =>
    pins.filter((pin) => pinPlace(pin) !== "dashboard");
  // Everyone's first: a tile given to all must not be lost between the two.
  if (shared) {
    const before = await listWorkspacePins();
    if (!before.data) return { error: before.error };
    const { error } = await setWorkspacePins([
      ...elsewhere(before.data.pins),
      ...placed(shared, "dashboard"),
    ]);
    if (error) return { error };
  }
  const before = await listMyPins();
  if (!before.data) return { error: before.error };
  const { error } = await setMyPins([
    ...elsewhere(before.data.pins),
    ...placed(mine, "dashboard"),
  ]);
  return { error };
}
