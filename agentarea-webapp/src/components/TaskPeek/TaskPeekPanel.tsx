"use client";

import { useCallback, useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { AnimatePresence, motion, useReducedMotion } from "framer-motion";
import { X } from "lucide-react";
import type { TaskConversationActivity } from "@/components/Chat/TaskConversation";
import EmptyState from "@/components/EmptyState";
import NotFoundScene from "@/components/illustrations/NotFoundScene";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import { Skeleton } from "@/components/ui/skeleton";
import type { TaskWithAgent } from "@/lib/api";
import { currentWorkspaceHeaders } from "@/lib/workspace-browser";
import { TaskPane } from "./TaskPane";
import { useTaskPeek } from "./TaskPeekContext";

// Below these there is no room for both: a page of columns needs more than a
// list that drops some of its own while a task is open.
const NARROW = "(max-width: 1679px)";
const NARROW_COMPACT = "(max-width: 1279px)";
const PANEL_WIDTH = 480;

/** What reading the open task gave: the task, gone (null), or why it failed. */
type TaskRead = { task: TaskWithAgent | null } | { error: string };

async function readTask(id: string, signal: AbortSignal): Promise<TaskRead> {
  const response = await fetch(`/api/tasks/${encodeURIComponent(id)}`, {
    headers: currentWorkspaceHeaders(),
    cache: "no-store",
    signal,
  });
  if (response.ok) return { task: (await response.json()) as TaskWithAgent };
  if (response.status === 404) return { task: null };
  const body = (await response.json().catch(() => null)) as {
    detail?: string;
  } | null;
  return { error: body?.detail ?? `HTTP ${response.status}` };
}

/**
 * The task open in `?task=`, beside the page: docked at its right edge on a
 * wide screen, a sheet over it on a narrower one.
 */
export default function TaskPeekPanel() {
  const t = useTranslations("InboxPage.detail");
  const peek = useTaskPeek();
  const selected = peek?.selected ?? null;
  const close = peek?.close;
  const compact = peek?.compact ?? false;
  const [narrow, setNarrow] = useState<boolean | null>(null);
  const reduceMotion = useReducedMotion();

  useEffect(() => {
    const query = window.matchMedia(compact ? NARROW_COMPACT : NARROW);
    const update = () => setNarrow(query.matches);
    update();
    query.addEventListener("change", update);
    return () => query.removeEventListener("change", update);
  }, [compact]);

  useEffect(() => {
    if (narrow !== false || !selected || !close) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.defaultPrevented) return;
      if (
        event.target instanceof HTMLElement &&
        event.target.closest(
          "input, textarea, select, [contenteditable=true], [role=dialog], [role=menu], [role=listbox]"
        )
      )
        return;
      close();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [narrow, selected, close]);

  if (!close || narrow === null) return null;

  if (narrow) {
    return (
      <Sheet open={selected !== null} onOpenChange={(open) => !open && close()}>
        <SheetContent
          side="right"
          aria-describedby={undefined}
          // The sheet itself, not its first button: focus must be inside for
          // the keyboard, without a ring on "open".
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            (event.currentTarget as HTMLElement).focus();
          }}
          className="flex h-full w-full max-w-none flex-col p-0 sm:max-w-[560px] [&>button]:hidden"
        >
          <SheetTitle className="sr-only">{t("task")}</SheetTitle>
          {selected && (
            <PeekedTask key={selected} taskId={selected} onClose={close} />
          )}
        </SheetContent>
      </Sheet>
    );
  }

  return (
    <AnimatePresence initial={false}>
      {selected && (
        <motion.aside
          key="task-peek"
          aria-label={t("task")}
          data-task-peek
          initial={{ width: 0, opacity: 0 }}
          animate={{ width: PANEL_WIDTH, opacity: 1 }}
          exit={{ width: 0, opacity: 0 }}
          transition={
            reduceMotion
              ? { duration: 0 }
              : { type: "spring", stiffness: 260, damping: 30, mass: 1 }
          }
          className="h-full shrink-0 overflow-hidden"
        >
          <div
            className="h-full border-l border-border"
            style={{ width: PANEL_WIDTH }}
          >
            <PeekedTask key={selected} taskId={selected} onClose={close} />
          </div>
        </motion.aside>
      )}
    </AnimatePresence>
  );
}

/** One task, read when it opens; its status then follows the live stream. */
function PeekedTask({
  taskId,
  onClose,
}: {
  taskId: string;
  onClose: () => void;
}) {
  const t = useTranslations("InboxPage.detail");
  const tTasks = useTranslations("TasksPage");
  const tCommon = useTranslations("Common");
  const [read, setRead] = useState<TaskRead | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [liveStatus, setLiveStatus] = useState<string | null>(null);

  useEffect(() => {
    const abort = new AbortController();
    readTask(taskId, abort.signal)
      .then(setRead)
      .catch((error: unknown) => {
        if (abort.signal.aborted) return;
        console.error("Failed to load task", error);
        setRead({
          error: error instanceof Error ? error.message : String(error),
        });
      });
    return () => abort.abort();
  }, [taskId, attempt]);

  const onActivityChange = useCallback((activity: TaskConversationActivity) => {
    if (activity.eventsLoading || activity.eventsError) return;
    setLiveStatus(activity.streamStatus);
  }, []);

  if (read && "task" in read && read.task) {
    return (
      <TaskPane
        task={read.task}
        status={liveStatus ?? read.task.status}
        withControls
        onClose={onClose}
        onActivityChange={onActivityChange}
      />
    );
  }

  return (
    <div className="flex h-full flex-col bg-background">
      <div className="flex justify-end px-5 py-3">
        <Button
          type="button"
          variant="ghost"
          size="xs"
          onClick={onClose}
          aria-label={t("close")}
          className="h-7 w-7 p-0"
        >
          <X size={14} strokeWidth={2} />
        </Button>
      </div>
      {!read ? (
        <div className="space-y-4 px-5" aria-hidden="true">
          <Skeleton className="h-7 w-2/3" />
          <Skeleton className="ml-auto h-16 w-1/2 rounded-lg" />
          <Skeleton className="h-24 w-3/4 rounded-lg" />
        </div>
      ) : "error" in read ? (
        <div className="px-4">
          <EmptyState
            variant="error"
            title={tTasks("taskLoadFailed")}
            description={read.error}
            action={{
              label: tCommon("retry"),
              onClick: () => {
                setRead(null);
                setAttempt((value) => value + 1);
              },
            }}
          />
        </div>
      ) : (
        <div className="px-4">
          <EmptyState
            title={tTasks("taskNotFound")}
            description={tTasks("taskNotFoundDescription")}
            visual={<NotFoundScene />}
            visualSize="sm"
          />
        </div>
      )}
    </div>
  );
}
