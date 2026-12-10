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
import {
  appPinRef,
  togglePin,
  type PinnableApp,
  type PinnedApp,
} from "@/lib/sidebarPins";
import { getSidebarPinsAction, setSidebarPinsAction } from "./actions";

type SidebarPins = {
  pins: PinnedApp[];
  isPinned: (app: PinnableApp) => boolean;
  toggle: (app: PinnableApp) => Promise<void>;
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
  const [pins, setPins] = useState<PinnedApp[]>([]);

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
    async (app: PinnableApp) => {
      const refs = togglePin(
        pins.map((p) => p.ref),
        appPinRef(app)
      );
      const { error } = await setSidebarPinsAction(refs);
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
      isPinned: (app) => pins.some((p) => p.ref === appPinRef(app)),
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
