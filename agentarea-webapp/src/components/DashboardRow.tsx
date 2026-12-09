import type { ReactNode } from "react";
import { AgentAvatar } from "@/components/AgentAvatar";
import { CollapsibleGroup } from "@/components/ui/group-header";
import { InteractiveListRow } from "@/components/ui/interactive-list-row";
import { StatusIndicator } from "@/components/ui/status-indicator";
import Link from "@/components/WorkspaceLink";
import type { StatusKind } from "@/lib/status";
import { cn } from "@/lib/utils";

export type RowAgentRef = { id: string; name: string };

/**
 * A dashboard list row on one line, laid out in fixed columns so rows line up:
 * status glyph, title with its detail, agent, time, and — when the list has
 * one — an amount. A missing value keeps its column empty.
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
    <Link href={href} className="block">
      <InteractiveListRow
        className="px-10 py-3"
        start={<span className="flex">{status}</span>}
      >
        <div className="flex w-full min-w-0 items-center gap-3 text-[12px] text-muted-foreground">
          <span className="flex min-w-0 flex-1 items-center gap-2">
            <span
              className={cn(
                "min-w-0 truncate text-[13px] font-medium text-foreground",
                detail && "max-w-[70%] shrink-0"
              )}
            >
              {title}
            </span>
            {count != null && count > 1 && (
              <span className="shrink-0 rounded-full bg-muted px-[7px] text-[11.5px] leading-[17px] tabular-nums">
                ×{count}
              </span>
            )}
            {detail && (
              <span className="min-w-0 flex-1 truncate">{detail}</span>
            )}
          </span>
          <span className="flex w-[120px] shrink-0 items-center gap-2">
            {agent && (
              <>
                <AgentAvatar agent={agent} size="xs" />
                <span className="truncate font-medium">{agent.name}</span>
              </>
            )}
          </span>
          <span className="w-[72px] shrink-0 truncate text-right font-mono">
            {time}
          </span>
          {amount !== undefined && (
            <span className="w-[64px] shrink-0 truncate text-right font-mono">
              {amount}
            </span>
          )}
        </div>
      </InteractiveListRow>
    </Link>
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
  icon,
  rows,
}: {
  label: string;
  rows: Row[];
} & ({ kind: StatusKind; icon?: never } | { icon: ReactNode; kind?: never })) {
  if (rows.length === 0) return null;
  return (
    <CollapsibleGroup
      label={label}
      count={rows.reduce((n, r) => n + (r.count ?? 1), 0)}
      icon={
        kind ? (
          <StatusIndicator kind={kind} size="sm" aria-label={label} />
        ) : (
          icon
        )
      }
      sticky={false}
      headerClassName="px-10 lg:sticky lg:top-0 lg:z-10"
    >
      {rows.map(({ key, ...row }) => (
        <DashboardRow key={key} {...row} />
      ))}
    </CollapsibleGroup>
  );
}
