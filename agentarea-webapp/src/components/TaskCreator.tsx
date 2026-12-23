"use client";

import { useTranslations } from "next-intl";
import { PersonAvatar } from "@/components/PersonAvatar";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import Link from "@/components/WorkspaceLink";

interface TaskCreatorProps {
  /** tasks.created_by — the principal that started the task. */
  userId?: string | null;
  /** Resolved display name, or null when the identity directory does not know the id. */
  name?: string | null;
  /** The channel they reached the agent through ("Chat", "API"), when the task recorded one. */
  via?: string;
}

/**
 * The person a task belongs to, rendered as avatar + name.
 *
 * Shown by `TaskSourceBadge` in place of a "Manual" chip: a task nobody
 * automated came from a person, and naming them says strictly more than the
 * word "Manual" ever did.
 *
 * Clicking filters the list down to that person's tasks — the only navigation
 * a task list can offer that is actually about them; there is no per-user page.
 *
 * An id the directory could not resolve is labelled as unknown and keeps the id
 * in a tooltip. It is deliberately not a link and never renders the raw id as
 * if it were a name: a uuid here is indistinguishable from a person actually
 * called that, which is the same trap `agent_name` avoids.
 */
export function TaskCreator({ userId, name, via }: TaskCreatorProps) {
  const t = useTranslations("TasksPage");

  if (!userId) {
    return <span className="text-caption text-muted-foreground">—</span>;
  }

  if (!name) {
    return (
      <TooltipProvider delayDuration={150}>
        <Tooltip>
          <TooltipTrigger asChild>
            <span className="inline-flex min-w-0 items-center gap-2">
              <PersonAvatar id={null} size={20} />
              <span className="truncate text-caption italic text-muted-foreground">
                {t("unknownCreator")}
              </span>
              {via && (
                <span className="shrink-0 text-caption text-muted-foreground">
                  · {via}
                </span>
              )}
            </span>
          </TooltipTrigger>
          <TooltipContent>
            <span className="font-mono text-caption">{userId}</span>
          </TooltipContent>
        </Tooltip>
      </TooltipProvider>
    );
  }

  return (
    <Link
      href={`/tasks?creator=${encodeURIComponent(userId)}`}
      // The row is itself clickable; without this the row's navigation wins.
      onClick={(event) => event.stopPropagation()}
      title={t("showTasksBy", { name })}
      className="group/creator inline-flex min-w-0 items-center gap-2 rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
    >
      <PersonAvatar id={userId} name={name} size={20} />
      <span className="truncate text-caption text-foreground transition-colors group-hover/creator:text-link group-hover/creator:underline group-hover/creator:underline-offset-2">
        {name}
      </span>
      {via && (
        <span className="shrink-0 text-caption text-muted-foreground">· {via}</span>
      )}
    </Link>
  );
}
