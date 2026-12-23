"use client";

import { useFormatter, useNow, useTranslations } from "next-intl";
import { formatRelative } from "@/components/Inbox/inboxShared";
import { TaskStatus } from "@/components/TaskStatus";
import { Hint } from "@/components/ui/hint";
import { cn } from "@/lib/utils";

/** The agent's most recent task, as the agents list shows it. */
export type LastTask = {
  description: string;
  status: string;
  created_at: string;
};

/**
 * When the agent last ran and how it ended. The request itself is an
 * instruction to the agent, not a label for a person, so it stays in the
 * tooltip.
 */
export function AgentLastTask({
  task,
  className,
}: {
  task: LastTask | null;
  className?: string;
}) {
  const t = useTranslations("AgentsPage");
  const format = useFormatter();
  const now = useNow();

  if (!task) {
    return (
      <span className={cn("text-caption text-muted-foreground", className)}>
        {t("noTasksYet")}
      </span>
    );
  }

  // A request can run to pages; the hint is a reminder, not the text.
  const request =
    task.description && task.description.length > 280
      ? `${task.description.slice(0, 280)}…`
      : task.description;
  return (
    <Hint label={request}>
      <span
        className={cn(
          "flex min-w-0 items-center gap-1.5 text-caption text-muted-foreground",
          className
        )}
      >
        <TaskStatus status={task.status} caption="never" />
        <span className="shrink-0 whitespace-nowrap">
          {formatRelative(format, now, task.created_at)}
        </span>
      </span>
    </Hint>
  );
}
