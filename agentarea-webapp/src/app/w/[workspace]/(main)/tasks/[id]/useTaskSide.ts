import { useCallback, useMemo, useState } from "react";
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
  const update = useCallback(
    (next: TabState) => {
      setIds(next.open);
      void setShown(next.active);
    },
    [setShown]
  );
  return useMemo(
    () => ({
      tabs,
      open: (...opened) =>
        update({
          open: opened.reduce(openTab, tabs).open,
          active: opened[0] ?? tabs.active,
        }),
      close: (id) => update(closeTab(tabs, id)),
      hide: () => update({ open: tabs.open, active: null }),
    }),
    [tabs, update]
  );
}
