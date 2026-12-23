"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { Pause, Play, Square } from "lucide-react";
import { LoadingSpinner } from "@/components/LoadingSpinner";
import { TaskRetryButton } from "@/components/TaskRetryButton";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { useTaskActions } from "@/hooks/useTaskActions";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import {
  pauseAgentTaskAction,
  resumeAgentTaskAction,
} from "@/lib/server-actions";

const FINISHED_STATUSES = ["completed", "failed", "cancelled"];

export type TaskControl = "pause" | "resume" | "cancel" | "retry";

interface TaskRunControlsProps {
  agentId: string;
  taskId: string;
  status: string;
  /** What the status endpoint says of a pause, which the status itself does not show. */
  paused?: boolean;
  /** Called once a control took effect, to reload or follow the task. */
  onChanged?: (control: TaskControl) => Promise<void> | void;
}

/**
 * Pause, resume and stop for the open task, and retry once it failed. A pause
 * is a signal the workflow honours at its next step and does not change the
 * task's status: the status endpoint reports it as `paused`, and this
 * control's own last action wins until the page reloads that status. A stop
 * cancels the work in flight; a message afterwards continues the conversation.
 */
export function TaskRunControls({
  agentId,
  taskId,
  status,
  paused: reportedPaused = false,
  onChanged,
}: TaskRunControlsProps) {
  const t = useTranslations("TasksPage.controls");
  const actions = useTaskActions(agentId, taskId);
  const [paused, setPaused] = useState<boolean | null>(null);
  const [busy, setBusy] = useState<TaskControl | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [confirmCancel, setConfirmCancel] = useState(false);

  const canRetry = status === "failed";
  if (FINISHED_STATUSES.includes(status) && !canRetry) return null;

  async function run(control: TaskControl) {
    setBusy(control);
    setError(null);
    const failed = t(`${control}Failed`);
    try {
      const result =
        control === "pause"
          ? await pauseAgentTaskAction(agentId, taskId)
          : control === "resume"
            ? await resumeAgentTaskAction(agentId, taskId)
            : control === "retry"
              ? await actions.retry()
              : await actions.cancel();
      if (result.error) {
        setError(apiErrorMessage(result, failed));
        return;
      }
      if (control === "pause") setPaused(true);
      if (control === "resume") setPaused(false);
      if (control === "cancel") setConfirmCancel(false);
      await onChanged?.(control);
    } catch (e) {
      console.error(`Failed to ${control} task`, e);
      setError(`${failed}: ${formatApiError(e)}`);
    } finally {
      setBusy(null);
    }
  }

  const isPaused = paused ?? (reportedPaused || status === "paused");
  const errorIndicator = error && (
    <StatusIndicator
      kind="failed"
      size="sm"
      className="min-w-0 max-w-[16rem] truncate text-caption"
      title={error}
    >
      {error}
    </StatusIndicator>
  );

  if (canRetry) {
    return (
      <div className="flex min-w-0 items-center gap-1.5">
        {errorIndicator}
        <TaskRetryButton
          busy={busy === "retry"}
          disabled={busy !== null}
          onRetry={() => run("retry")}
        />
      </div>
    );
  }

  return (
    <div className="flex min-w-0 items-center gap-1.5">
      {errorIndicator}
      {isPaused ? (
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => run("resume")}
          disabled={busy !== null}
          aria-label={t("resume")}
        >
          {busy === "resume" ? <LoadingSpinner size="sm" /> : <Play />}
          <span className="hidden sm:inline">{t("resume")}</span>
        </Button>
      ) : (
        status === "running" && (
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => run("pause")}
            disabled={busy !== null}
            aria-label={t("pause")}
          >
            {busy === "pause" ? <LoadingSpinner size="sm" /> : <Pause />}
            <span className="hidden sm:inline">{t("pause")}</span>
          </Button>
        )
      )}
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={() => setConfirmCancel(true)}
        disabled={busy !== null}
        aria-label={t("cancel")}
        className="text-status-danger hover:border-status-danger hover:bg-status-danger/10 hover:text-status-danger"
      >
        <Square />
        <span className="hidden sm:inline">{t("cancel")}</span>
      </Button>

      <Dialog
        open={confirmCancel}
        onOpenChange={(open) =>
          !open && busy !== "cancel" && setConfirmCancel(false)
        }
      >
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>{t("cancelTitle")}</DialogTitle>
            <DialogDescription>{t("cancelDescription")}</DialogDescription>
          </DialogHeader>
          {error && (
            <StatusIndicator kind="failed" size="sm" className="text-caption">
              {error}
            </StatusIndicator>
          )}
          <DialogFooter className="gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setConfirmCancel(false)}
              disabled={busy === "cancel"}
            >
              {t("keepRunning")}
            </Button>
            <Button
              type="button"
              variant="destructive"
              size="sm"
              onClick={() => run("cancel")}
              disabled={busy === "cancel"}
            >
              {busy === "cancel" ? (
                <LoadingSpinner variant="light" size="sm" />
              ) : (
                <Square />
              )}
              {t("cancelConfirm")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
