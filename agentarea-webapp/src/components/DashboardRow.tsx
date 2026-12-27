import type { ReactNode } from "react";
import { AgentAvatar } from "@/components/AgentAvatar";
import PeekLink from "@/components/TaskPeek/PeekLink";
import { CollapsibleGroup } from "@/components/ui/group-header";
import { InteractiveListRow } from "@/components/ui/interactive-list-row";
import { StatusIndicator } from "@/components/ui/status-indicator";
import type { StatusKind } from "@/lib/status";
import { cn } from "@/lib/utils";

export type RowAgentRef = { id: string; name: string };

/**
 * A dashboard list row on one line, laid out in fixed columns so rows line up:
 * status glyph, title with its detail, agent, time, and — when the list has
 * one — an amount. A missing value keeps its column empty. On a phone the
 * detail goes under the title and the agent is its avatar alone.
 */
export function DashboardRow({
  href,
  status,
  title,
  count,
  detail,
  agent,
  time,
  amount,
}: {
  href: string;
  status: ReactNode;
  title: string;
  /** How many runs the row stands for, when it folds several. */
  count?: number;
  detail?: string | null;
  agent?: RowAgentRef | null;
  time?: string | null;
  /** Leave undefined in a list without amounts; null is an empty cell. */
  amount?: string | null;
}) {
  return (
    <PeekLink href={href} className="block">
      <InteractiveListRow
        className="px-10 py-3"
        start={<span className="flex">{status}</span>}
      >
        <div className="flex w-full min-w-0 items-center gap-3 text-caption text-muted-foreground">
          <span className="min-w-0 flex-1 items-center gap-2 md:flex">
            <span className="flex min-w-0 items-center gap-2 md:contents">
              <span
                className={cn(
                  "min-w-0 truncate text-control font-medium text-foreground",
                  detail && "md:max-w-[70%] md:shrink-0"
                )}
              >
                {title}
              </span>
              {count != null && count > 1 && (
                <span className="shrink-0 rounded-full bg-muted px-[7px] text-caption tabular-nums">
                  ×{count}
                </span>
              )}
            </span>
            {detail && (
              <span className="block min-w-0 truncate md:flex-1">{detail}</span>
            )}
          </span>
          <span
            className={cn(
              "shrink-0 items-center gap-2 md:flex md:w-[120px]",
              agent ? "flex" : "hidden"
            )}
          >
            {agent && (
              <>
                <AgentAvatar agent={agent} size="xs" />
                <span className="hidden truncate font-medium md:block">
                  {agent.name}
                </span>
              </>
            )}
          </span>
          <span className="shrink-0 truncate text-right font-mono md:w-[72px]">
            {time}
          </span>
          {amount !== undefined && (
            <span className="w-[64px] shrink-0 truncate text-right font-mono">
              {amount}
            </span>
          )}
        </div>
      </InteractiveListRow>
    </PeekLink>
  );
}

export type Row = {
  key: string;
  href: string;
  status: ReactNode;
  title: string;
  count?: number;
  detail?: string | null;
  agent?: RowAgentRef | null;
  time?: string | null;
  amount?: string | null;
};

/**
 * A collapsible group of dashboard rows; nothing when it has none. The header
 * counts runs, so a folded row counts as many. Its glyph is the status of
 * `kind`, or `icon` when the group is not a status (a workspace).
 */
export function RowGroup({
  label,
  kind,
  rows,
}: {
  label: string;
  kind: StatusKind;
  rows: Row[];
}) {
  if (rows.length === 0) return null;
  return (
    <CollapsibleGroup
      label={label}
      count={rows.reduce((n, r) => n + (r.count ?? 1), 0)}
      icon={<StatusIndicator kind={kind} size="sm" aria-label={label} />}
      sticky={false}
      headerClassName="px-10 lg:sticky lg:top-0 lg:z-10"
    >
      {rows.map(({ key, ...row }) => (
        <DashboardRow key={key} {...row} />
      ))}
    </CollapsibleGroup>
  );
}
