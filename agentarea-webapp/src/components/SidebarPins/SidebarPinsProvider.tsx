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
import { samePin, type PinnedItem } from "@/lib/sidebarPins";
import { getPinsAction, togglePinAction, type WorkspacePins } from "./actions";

type Whose = "mine" | "shared";

type SidebarPins = {
  /** What the sidebar shows. */
  sidebar: PinnedItem[];
  /** Whether the person may pin for every member. */
  canShare: boolean;
  isPinned: (whose: Whose, pin: SidebarPin) => boolean;
  toggle: (whose: Whose, pin: SidebarPin) => Promise<void>;
  /** After pins were changed another way. */
  reload: () => Promise<void>;
};

const SidebarPinsContext = createContext<SidebarPins | null>(null);

const NOTHING: WorkspacePins = {
  mine: [],
  shared: [],
  sidebar: [],
  canShare: false,
};

/**
 * What is pinned in this workspace, by the person and for everyone, shared by
 * the sidebar that draws it and the pages that pin and unpin.
 */
export function SidebarPinsProvider({
  workspace,
  children,
}: {
  workspace: string | null;
  children: ReactNode;
}) {
  const [pins, setPins] = useState<WorkspacePins>(NOTHING);

  const load = useCallback(async () => {
    const result = await getPinsAction();
    if (result.error || !result.data) {
      console.error("Failed to load pins", result.error);
      return;
    }
    setPins(result.data);
  }, []);

  useEffect(() => {
    if (!workspace) return;
    void load();
  }, [workspace, load]);

  const toggle = useCallback(
    async (whose: Whose, pin: SidebarPin) => {
      const { error } = await togglePinAction(whose, pin);
      if (error) {
        console.error("Failed to save pins", error);
        return;
      }
      await load();
    },
    [load]
  );

  const value = useMemo<SidebarPins>(
    () => ({
      sidebar: pins.sidebar,
      canShare: pins.canShare,
      isPinned: (whose, pin) => pins[whose].some((p) => samePin(p, pin)),
      toggle,
      reload: load,
    }),
    [pins, toggle, load]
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
