"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { ChevronDown } from "lucide-react";
import type {
  A2UIActionHandler,
  HumanInputSecretValue,
} from "@/components/Chat/types";
import { summarizeToolGroup } from "@/components/Chat/utils/describeToolCall";
import {
  containsUnavailableToolValue,
  TOOL_DETAILS_UNAVAILABLE,
} from "@/components/Chat/utils/toolDetails";
import { StatusIndicator } from "@/components/ui/status-indicator";
import type { Part } from "@/lib/events/contract";
import { PartRenderer } from "@/lib/events/parts/PartRenderer";
import type { StatusKind } from "@/lib/status";
import { cn } from "@/lib/utils";
import { workDuration, type ActivityRun } from "./activityView";

/** "2 min 29 s", as the work line says how long it took. */
function formatDuration(
  ms: number,
  t: (key: string, values: Record<string, number>) => string
): string {
  const seconds = Math.round(ms / 1000);
  const minutes = Math.floor(seconds / 60);
  const hours = Math.floor(minutes / 60);
  if (hours > 0) return t("hoursMinutes", { hours, minutes: minutes % 60 });
  return minutes > 0
    ? t("minutesSeconds", { minutes, seconds: seconds % 60 })
    : t("seconds", { seconds });
}

interface ActivityGroupProps {
  run: ActivityRun;
  onFormSubmit?: (
    id: string,
    answers: Record<string, unknown>,
    secrets: Record<string, HumanInputSecretValue>
  ) => void;
  onA2UIAction?: A2UIActionHandler;
  isInteractionClosed?: (part: Part) => boolean;
  /** The task is paused: an open run is held, not working. */
  paused?: boolean;
}

export function ActivityGroup({
  run,
  onFormSubmit,
  onA2UIAction,
  isInteractionClosed,
  paused = false,
}: ActivityGroupProps) {
  const t = useTranslations("Chat.ActivityGroup");
  const [userOpen, setUserOpen] = useState<boolean | null>(null);
  const open = userOpen ?? !run.completed;
  const hasUnavailableDetails = run.parts.some(
    (part) =>
      part.kind === "tool" &&
      [
        part.data.arguments,
        part.data.args,
        part.data.result,
        part.data.error,
        part.data.message,
        part.data.execution_time,
      ].some(containsUnavailableToolValue)
  );
  const toolParts = run.parts.filter((part) => part.kind === "tool");
  const actionSummary = summarizeToolGroup(
    toolParts.map((part) =>
      typeof part.data.tool_name === "string"
        ? part.data.tool_name
        : typeof part.data.name === "string"
          ? part.data.name
          : "tool"
    )
  )
    .map(({ category, count }) => t(`toolGroup.${category}`, { count }))
    .join(", ");
  const took = workDuration(run.parts);
  const duration =
    took !== null && took >= 1000 ? formatDuration(took, t) : null;
  // Read as a coding agent's log reads: what it is doing while it works, how
  // long it worked once it is done; what it ran is one click away.
  const summary = !run.completed
    ? paused
      ? t("paused")
      : t("working")
    : run.terminalType === "task.failed"
      ? duration
        ? t("failedAfter", { duration })
        : t("workFailed")
      : run.terminalType === "task.cancelled"
        ? duration
          ? t("stoppedAfter", { duration })
          : t("workStopped")
        : duration
          ? t("workedFor", { duration })
          : actionSummary || t("workCompleted");
  const marker: StatusKind | null = !run.completed
    ? paused
      ? "paused"
      : "running"
    : run.terminalType === "task.failed"
      ? "failed"
      : null;

  return (
    <details open={open} className="min-w-0">
      <summary
        aria-expanded={open}
        onClick={(event) => {
          event.preventDefault();
          setUserOpen(!open);
        }}
        className="flex w-fit cursor-pointer list-none flex-wrap items-center gap-1.5 rounded-md px-2 py-1 text-[13px] leading-5 text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring [&::-webkit-details-marker]:hidden"
      >
        {marker && (
          <StatusIndicator
            kind={marker}
            size="sm"
            aria-hidden
            className="shrink-0"
          />
        )}
        <span className="first-letter:uppercase">{summary}</span>
        {run.errorCount > 0 && (
          <>
            <span className="text-muted-foreground/60" aria-hidden>
              ·
            </span>
            <StatusIndicator kind="failed" size="sm">
              {t("failed", { count: run.errorCount })}
            </StatusIndicator>
          </>
        )}
        <ChevronDown
          aria-hidden
          className={cn(
            "h-3.5 w-3.5 transition-transform motion-reduce:transition-none",
            !open && "-rotate-90"
          )}
        />
      </summary>
      <div className="space-y-0.5 pb-1 pl-5">
        {run.parts.map((part) => (
          <PartRenderer
            key={part.partId}
            part={part}
            interactionClosed={isInteractionClosed?.(part)}
            onFormSubmit={onFormSubmit}
            onA2UIAction={onA2UIAction}
            onToolInspect={() => setUserOpen(true)}
            suppressUnavailableDetails={hasUnavailableDetails}
          />
        ))}
        {hasUnavailableDetails && (
          <p className="px-1 pt-1 text-[11px] leading-5 text-muted-foreground">
            {TOOL_DETAILS_UNAVAILABLE}
          </p>
        )}
      </div>
    </details>
  );
}

export default ActivityGroup;
