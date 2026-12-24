"use client";

import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { parseAsString, useQueryState } from "nuqs";
import {
  useWorkspacePathname,
  useWorkspaceRouter,
} from "@/hooks/useWorkspaceNavigation";
import { TASK_PEEK_PARAM, taskIdFromHref } from "@/lib/task-peek";

/** A phone has no room beside the page: a task opens as its page there. */
const PHONE = "(max-width: 767px)";

/** The page's address without the open task, to tell whether it moved since. */
function pageAddress(): string {
  const url = new URL(window.location.href);
  url.searchParams.delete(TASK_PEEK_PARAM);
  return `${url.pathname}${url.search}`;
}

interface TaskPeekValue {
  /** The task open beside the page (`?task=`). */
  selected: string | null;
  open: (taskId: string) => void;
  close: () => void;
  /** The page keeps its shape beside the panel, so it may dock on a smaller screen. */
  compact: boolean;
  setCompact: (compact: boolean) => void;
}

const TaskPeekContext = createContext<TaskPeekValue | null>(null);

/** Lets any page under it open a task beside itself instead of leaving. */
export function TaskPeekProvider({
  enabled,
  children,
}: {
  enabled: boolean;
  children: ReactNode;
}) {
  const [selected, setSelected] = useQueryState(TASK_PEEK_PARAM, parseAsString);
  const router = useWorkspaceRouter();
  // A task's own page already has its panels on the right.
  const onTaskPage = taskIdFromHref(
    useWorkspacePathname().split("/").slice(0, 3).join("/")
  );

  const [compact, setCompact] = useState(false);
  // The page the panel was opened over, when opening it added a history entry.
  const openedOver = useRef<string | null>(null);

  const open = useCallback(
    (taskId: string) => {
      if (onTaskPage || window.matchMedia(PHONE).matches) {
        router.push(`/tasks/${taskId}`);
        return;
      }
      // Back closes the panel, however many tasks were looked through.
      if (!selected) openedOver.current = pageAddress();
      void setSelected(taskId, { history: selected ? "replace" : "push" });
    },
    [onTaskPage, router, selected, setSelected]
  );
  const close = useCallback(() => {
    // Closing takes the entry opening added back off, or the next Back would
    // do nothing; a page filtered since then only drops the param.
    const over = openedOver.current;
    openedOver.current = null;
    if (over !== null && over === pageAddress()) window.history.back();
    else void setSelected(null);
  }, [setSelected]);

  const value = useMemo(
    () => (enabled ? { selected, open, close, compact, setCompact } : null),
    [enabled, selected, open, close, compact]
  );
  return (
    <TaskPeekContext.Provider value={value}>
      {children}
    </TaskPeekContext.Provider>
  );
}

/** Null where the shell does not open tasks beside the page. */
export function useTaskPeek(): TaskPeekValue | null {
  return useContext(TaskPeekContext);
}

/** Shows a task: beside the page where that is possible, else on its own page. */
export function useOpenTask(): (taskId: string) => void {
  const peek = useTaskPeek();
  const router = useWorkspaceRouter();
  const open = peek?.open;
  return useCallback(
    (taskId) => (open ? open(taskId) : router.push(`/tasks/${taskId}`)),
    [open, router]
  );
}
