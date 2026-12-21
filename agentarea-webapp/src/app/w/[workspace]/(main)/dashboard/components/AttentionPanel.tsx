import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { Shield } from "lucide-react";
import type {
  Blockers,
  BrokenConnection,
  BrokenTrigger,
  Health,
} from "@/api/client";
import { BoardSectionHeader } from "@/components/board";
import { RowGroup, type Row } from "@/components/DashboardRow";
import { StatusIndicator } from "@/components/ui/status-indicator";
import {
  getBrokenConnectionStatusPresentation,
  getBrokenTriggerStatusPresentation,
  type StatusKind,
} from "@/lib/status";
import { cn } from "@/lib/utils";
import { formatRelTime } from "./relTime";
import { firstLine, groupStopped, newestFirst } from "./stopped";

/** What waits on a person, what stopped, and what is broken; an all-clear when nothing is. */
export function AttentionPanel({
  blockers,
  health,
}: {
  blockers: Blockers;
  health: Health;
}) {
  const t = useTranslations("DashboardPage");
  const ago = (iso: string | null) => formatRelTime(iso, t);
  const glyph = (kind: StatusKind, label: string) => (
    <StatusIndicator kind={kind} size="sm" aria-label={label} />
  );

  const taskRow = (
    b: { task_id: string; agent_id: string; agent_name?: string | null },
    kind: StatusKind,
    label: string,
    title: string,
    at: string | null
  ): Row => ({
    key: `${label}-${b.task_id}`,
    href: `/tasks/${b.task_id}`,
    status: glyph(kind, label),
    title,
    detail: label,
    agent: b.agent_name ? { id: b.agent_id, name: b.agent_name } : null,
    time: ago(at),
  });

  const decision: Row[] = newestFirst(
    [
      ...blockers.hitl.map((b) => ({
        at: b.created_at,
        row: taskRow(
          b,
          "attention",
          t("waitingFor", { status: b.status }),
          b.description,
          b.created_at
        ),
      })),
      ...blockers.awaiting_continuation.map((b) => ({
        at: b.created_at,
        row: taskRow(
          b,
          "attention",
          t("waitingFor", { status: "waiting_for_continuation" }),
          b.description,
          b.created_at
        ),
      })),
    ],
    (d) => d.at
  ).map((d) => d.row);

  const stopped: Row[] = groupStopped(
    blockers.blocked_24h,
    blockers.failed_24h
  ).map((g) => {
    const blocked = g.kind === "blocked";
    const label = blocked ? t("blocked") : t("failed");
    return {
      ...taskRow(
        g.latest,
        blocked ? "attention" : "failed",
        label,
        g.title || g.reason || (blocked ? t("taskBlocked") : t("taskFailed")),
        g.latest.occurred_at
      ),
      detail: g.title && g.reason ? `${label} · ${g.reason}` : label,
      key: g.key,
      count: g.count,
    };
  });

  const connectionRow = (c: BrokenConnection): Row => {
    const label = t(`connectionReason.${c.reason}`);
    const error = firstLine(c.error);
    return {
      key: `connection-${c.instance_id}`,
      href: `/connections/${c.instance_id}`,
      status: glyph(
        getBrokenConnectionStatusPresentation(c.reason).kind,
        label
      ),
      title: c.name,
      detail: error ? `${label} · ${error}` : label,
      time: c.at ? ago(c.at) : null,
    };
  };

  const triggerRow = (tr: BrokenTrigger): Row => {
    const label = t(`triggerReason.${tr.reason}`, {
      count: tr.consecutive_failures,
      threshold: tr.failure_threshold,
    });
    return {
      key: `trigger-${tr.trigger_id}`,
      href: `/triggers/${tr.trigger_id}`,
      status: glyph(getBrokenTriggerStatusPresentation(tr.reason).kind, label),
      title: tr.name,
      detail: label,
      agent: tr.agent_name ? { id: tr.agent_id, name: tr.agent_name } : null,
      time: tr.last_execution_at ? ago(tr.last_execution_at) : null,
    };
  };

  const broken: Row[] = newestFirst(
    [
      ...health.connections.map((c) => ({ at: c.at, row: connectionRow(c) })),
      ...health.triggers.map((tr) => ({
        at: tr.last_execution_at,
        row: triggerRow(tr),
      })),
    ],
    (b) => b.at
  ).map((b) => b.row);

  const total = [...decision, ...stopped, ...broken].reduce(
    (n, r) => n + (r.count ?? 1),
    0
  );

  let body: ReactNode;
  if (total === 0) {
    body = (
      <div className="flex items-start gap-2.5 px-10 py-5">
        <StatusIndicator
          kind="done"
          className="mt-px"
          aria-label={t("allClearTitle")}
        />
        <div className="min-w-0 text-[13px]">
          <span className="font-medium text-foreground">
            {t("allClearTitle")}
          </span>
          <span className="text-muted-foreground">
            {" — "}
            {t("allClearHint")}
          </span>
        </div>
      </div>
    );
  } else {
    body = (
      <>
        <RowGroup
          label={t("waitingForDecision")}
          kind="attention"
          rows={decision}
        />
        <RowGroup label={t("stopped")} kind="failed" rows={stopped} />
        <RowGroup label={t("broken")} kind="failed" rows={broken} />
      </>
    );
  }

  return (
    <div className="flex min-h-0 flex-col">
      <div className="border-b border-zinc-200 px-10 pb-5 pt-7 dark:border-zinc-700">
        <BoardSectionHeader
          icon={<Shield />}
          color="hsl(var(--foreground))"
          title={t("attention")}
          pill={total}
        />
      </div>
      <div className={cn(total > 0 && "lg:h-[264px] lg:overflow-y-auto")}>
        {body}
      </div>
    </div>
  );
}
