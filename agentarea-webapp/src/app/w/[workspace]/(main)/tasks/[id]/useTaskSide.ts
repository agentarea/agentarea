import { useCallback, useLayoutEffect, useMemo, useRef, useState } from "react";
import { parseAsString, useQueryState } from "nuqs";
import {
  closeTab,
  openTab,
  withActive,
  type TabState,
} from "@/components/files/tab-state";
import { readSideTab } from "@/lib/task-side";

export interface TaskSide {
  /** What is open beside the conversation; `active` null shows the info panel. */
  tabs: TabState;
  /** Opens each tab and shows the first. */
  open: (...ids: string[]) => void;
  close: (id: string) => void;
  /** Goes back to the info panel; the tabs stay for the next time. */
  hide: () => void;
}

/** The tabs beside the conversation. The one on screen is in the URL. */
export function useTaskSide(): TaskSide {
  const [shown, setShown] = useQueryState("side", parseAsString);
  const [ids, setIds] = useState<string[]>([]);
  const tabs = useMemo(
    () => withActive(ids, shown && readSideTab(shown) ? shown : null),
    [ids, shown]
  );
  // An opener may have waited for the browser that runs: it adds to the tabs
  // of the moment it is done, and to none once the page is gone.
  const latest = useRef<TabState | null>(tabs);
  useLayoutEffect(() => {
    latest.current = tabs;
    return () => {
      latest.current = null;
    };
  }, [tabs]);
  const update = useCallback(
    (change: (now: TabState) => TabState) => {
      if (!latest.current) return;
      const next = change(latest.current);
      latest.current = next;
      setIds(next.open);
      void setShown(next.active);
    },
    [setShown]
  );
  return useMemo(
    () => ({
      tabs,
      open: (...opened) =>
        update((now) => ({
          open: opened.reduce(openTab, now).open,
          active: opened[0] ?? now.active,
        })),
      close: (id) => update((now) => closeTab(now, id)),
      hide: () => update((now) => ({ open: now.open, active: null })),
    }),
    [tabs, update]
  );
}
