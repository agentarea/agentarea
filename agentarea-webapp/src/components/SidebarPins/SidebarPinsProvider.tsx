"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import type { SidebarPin } from "@/api/client/types.gen";
import { samePin, togglePin, type PinnedItem } from "@/lib/sidebarPins";
import { getSidebarPinsAction, setSidebarPinsAction } from "./actions";

type SidebarPins = {
  pins: PinnedItem[];
  isPinned: (pin: SidebarPin) => boolean;
  toggle: (pin: SidebarPin) => Promise<void>;
};

const SidebarPinsContext = createContext<SidebarPins | null>(null);

/**
 * What the person pinned to their sidebar of this workspace, shared by the
 * sidebar that draws it and the pages that pin and unpin.
 */
export function SidebarPinsProvider({
  workspace,
  children,
}: {
  workspace: string | null;
  children: ReactNode;
}) {
  const [pins, setPins] = useState<PinnedItem[]>([]);

  const load = useCallback(async () => {
    const result = await getSidebarPinsAction();
    if (result.error || !result.data) {
      console.error("Failed to load sidebar pins", result.error);
      return;
    }
    setPins(result.data);
  }, []);

  useEffect(() => {
    if (!workspace) return;
    void load();
  }, [workspace, load]);

  const toggle = useCallback(
    async (pin: SidebarPin) => {
      const { error } = await setSidebarPinsAction(togglePin(pins, pin));
      if (error) {
        console.error("Failed to save sidebar pins", error);
        return;
      }
      await load();
    },
    [pins, load]
  );

  const value = useMemo<SidebarPins>(
    () => ({
      pins,
      isPinned: (pin) => pins.some((p) => samePin(p, pin)),
      toggle,
    }),
    [pins, toggle]
  );

  return (
    <SidebarPinsContext.Provider value={value}>
      {children}
    </SidebarPinsContext.Provider>
  );
}

export function useSidebarPins(): SidebarPins {
  const pins = useContext(SidebarPinsContext);
  if (!pins) {
    throw new Error("useSidebarPins is used outside SidebarPinsProvider");
  }
  return pins;
}
