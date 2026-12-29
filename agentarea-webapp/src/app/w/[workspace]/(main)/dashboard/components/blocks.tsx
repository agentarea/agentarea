import {
  useFormatter,
  useLocale,
  useTranslations,
  type useFormatter as UseFormatter,
} from "next-intl";
import type { DashboardResponse } from "@/api/client";
import { AgentAvatar } from "@/components/AgentAvatar";
import { CapMeter, capTone } from "@/components/CapMeter";
import { SpendTrendChart } from "@/components/charts/SpendTrendChart";
import { TaskStatus } from "@/components/TaskStatus";
import {
  Tile,
  TileNumber,
  TileRows,
  type TileRow,
} from "@/components/Tiles/Tile";
import { StatusIndicator } from "@/components/ui/status-indicator";
import Link from "@/components/WorkspaceLink";
import type { TileSize } from "@/lib/apps/mcp/tools";
import type { BlockName } from "@/lib/dashboard-tiles";
import { formatDate } from "@/lib/dates";
import { formatMoney } from "@/lib/money";
import {
  getBrokenConnectionStatusPresentation,
  getBrokenTriggerStatusPresentation,
  type StatusKind,
} from "@/lib/status";
import { expectedRuns } from "../../tasks/upcoming/upcoming";
import { formatRelTime } from "./relTime";
import { firstLine, groupStopped, newestFirst } from "./stopped";
import { agentsWork } from "./summary";

type BlockProps = {
  size: TileSize;
  data: DashboardResponse;
  currency: string | null;
};

/** Where each block's title leads. */
export const BLOCK_HREF: Record<BlockName, string> = {
  attention: "/inbox",
  agents: "/tasks",
  spend: "/budgets",
  schedule: "/tasks/upcoming",
};

/** What waits on a person, then what stopped, then what is broken. */
function useAttention({ data: { blockers, health }, currency }: BlockProps) {
  const t = useTranslations("DashboardPage");
  const locale = useLocale();
  const row = (
    kind: StatusKind,
    label: string,
    rest: Omit<TileRow, "start">
  ): TileRow => ({
    ...rest,
    start: <StatusIndicator kind={kind} size="sm" aria-label={label} />,
  });

  const waiting = newestFirst(
    [
      ...blockers.hitl.map((b) => ({ ...b, reason: b.status })),
      ...blockers.awaiting_continuation.map((b) => ({
        ...b,
        reason: "waiting_for_continuation",
      })),
    ],
    (b) => b.created_at
  ).map((b) => {
    const label = t("waitingFor", { status: b.reason });
    return row("attention", label, {
      key: `waiting-${b.task_id}`,
      href: `/tasks/${b.task_id}`,
      title: b.description,
      detail: b.agent_name ?? label,
      time: formatRelTime(b.created_at, t),
    });
  });
  const wallets = blockers.wallet_exhausted.map((w) => {
    const label = t("budgetExhausted", {
      amount: formatMoney(Number(w.budget_usd), currency, locale),
      period: w.period,
    });
    return row("attention", label, {
      key: `wallet-${w.agent_id}`,
      href: `/agents/${w.agent_id}`,
      title: label,
      detail: w.agent_name,
    });
  });
  const stopped = groupStopped(blockers.blocked_24h, blockers.failed_24h).map(
    (g) => {
      const blocked = g.kind === "blocked";
      return row(
        blocked ? "attention" : "failed",
        blocked ? t("blocked") : t("failed"),
        {
          key: g.key,
          href: `/tasks/${g.latest.task_id}`,
          title:
            g.title ||
            g.reason ||
            (blocked ? t("taskBlocked") : t("taskFailed")),
          count: g.count,
          detail: g.latest.agent_name,
          time: formatRelTime(g.latest.occurred_at, t),
        }
      );
    }
  );
  const broken = newestFirst(
    [
      ...health.connections.map((c) => {
        const label = t(`connectionReason.${c.reason}`);
        return {
          at: c.at,
          row: row(
            getBrokenConnectionStatusPresentation(c.reason).kind,
            label,
            {
              key: `connection-${c.instance_id}`,
              href: `/connections/${c.instance_id}`,
              title: c.name,
              detail: firstLine(c.error) ?? label,
              time: c.at ? formatRelTime(c.at, t) : null,
            }
          ),
        };
      }),
      ...health.triggers.map((tr) => {
        const label = t(`triggerReason.${tr.reason}`, {
          count: tr.consecutive_failures,
          threshold: tr.failure_threshold,
        });
        return {
          at: tr.last_execution_at,
          row: row(getBrokenTriggerStatusPresentation(tr.reason).kind, label, {
            key: `trigger-${tr.trigger_id}`,
            href: `/triggers/${tr.trigger_id}`,
            title: tr.name,
            detail: label,
            time: tr.last_execution_at
              ? formatRelTime(tr.last_execution_at, t)
              : null,
          }),
        };
      }),
    ],
    (b) => b.at
  ).map((b) => b.row);
  return [...waiting, ...wallets, ...stopped, ...broken];
}

function Attention(props: BlockProps) {
  const t = useTranslations("DashboardPage");
  const rows = useAttention(props);
  const total = rows.reduce((n, r) => n + (r.count ?? 1), 0);
  if (total === 0) {
    return (
      <div className="flex items-start gap-2 px-3.5 pt-1 text-compact">
        <StatusIndicator
          kind="done"
          size="sm"
          className="mt-1"
          aria-label={t("allClearTitle")}
        />
        {t("allClearTitle")}
      </div>
    );
  }
  if (props.size === "small") {
    return (
      <TileNumber value={total}>
        <span className="line-clamp-2">{rows[0].title}</span>
      </TileNumber>
    );
  }
  return (
    <TileRows
      rows={rows}
      size={props.size}
      more={{
        href: BLOCK_HREF.attention,
        label: (count) => t("tileMore", { count }),
      }}
    />
  );
}

function Agents({ size, data }: BlockProps) {
  const t = useTranslations("DashboardPage");
  const work = agentsWork(data.active_tasks, data.recent_tasks, data.blockers);
  if (work.length === 0) {
    return (
      <Link
        href="/agents"
        className="px-3.5 pt-1 text-compact text-muted-foreground hover:text-foreground"
      >
        {t("noTasks")} {t("noTasksAction")}
      </Link>
    );
  }
  return (
    <TileRows
      size={size}
      more={{
        href: BLOCK_HREF.agents,
        label: (count) => t("tileMore", { count }),
      }}
      rows={work.map((w) => ({
        key: w.agentId,
        href: `/tasks/${w.taskId}`,
        start: (
          <AgentAvatar
            agent={{ id: w.agentId, name: w.agentName ?? "" }}
            size="xs"
          />
        ),
        title: w.title || t("untitledTask"),
        detail: (
          <span className="flex items-center gap-1.5">
            <span className="truncate">{w.agentName ?? t("deletedAgent")}</span>
            <TaskStatus status={w.status} caption="never" />
          </span>
        ),
        time: formatRelTime(w.at, t),
      }))}
    />
  );
}

function Spend({ size, data: { spend, daily_spend }, currency }: BlockProps) {
  const t = useTranslations("DashboardPage");
  const locale = useLocale();
  // Money arrives as decimal strings; numbers are only for display and charts.
  const fmt = (v: string) => formatMoney(Number(v), currency, locale);
  const pct = spend.pct_of_cap ?? 0;
  const number = (
    <TileNumber value={fmt(spend.mtd_usd)}>
      {spend.cap_usd === null ? (
        t("monthToDate")
      ) : (
        <>
          <span className={capTone(pct)}>
            {t("budgetUsage", { pct: pct.toFixed(0), cap: fmt(spend.cap_usd) })}
          </span>
          <CapMeter pct={pct} className="mt-1.5" />
        </>
      )}
      <div className="mt-1.5">
        {t("today")}: {fmt(spend.today_usd)}
      </div>
    </TileNumber>
  );
  if (size === "small") return number;
  return (
    <div className="flex min-h-0 flex-1">
      <div className="w-[42%] shrink-0">{number}</div>
      <div className="min-w-0 flex-1 pr-2">
        <SpendTrendChart
          data={daily_spend.map((p) => ({ date: p.date, usd: Number(p.usd) }))}
          height={134}
          locale={locale}
          currency={currency}
          seriesLabel={t("spend")}
        />
      </div>
    </div>
  );
}

function dayLabel(
  format: ReturnType<typeof UseFormatter>,
  iso: string,
  today: string
) {
  const day = formatDate(format, iso);
  return day === today
    ? today
    : format.dateTime(new Date(iso), { weekday: "short", day: "numeric" });
}

/** What starts next, each trigger once. */
function UpNext({ size, data: { schedule } }: BlockProps) {
  const t = useTranslations("DashboardPage");
  const format = useFormatter();
  const now = new Date();
  const today = formatDate(format, now.toISOString());
  const runs = expectedRuns(schedule.runs, schedule.frequent, now);
  const when = (iso: string) => {
    const time = formatDate(format, iso, "time");
    const day = dayLabel(format, iso, today);
    return day === today ? time : `${day}, ${time}`;
  };
  if (runs.length === 0) {
    return (
      <Link
        href="/triggers/create"
        className="px-3.5 pt-1 text-compact text-muted-foreground hover:text-foreground"
      >
        {t("nothingScheduled")}
      </Link>
    );
  }
  if (size === "small") {
    return (
      <TileNumber value={when(runs[0].firesAt)}>
        <span className="line-clamp-2">{runs[0].title}</span>
      </TileNumber>
    );
  }
  return (
    <TileRows
      size={size}
      more={{
        href: BLOCK_HREF.schedule,
        label: (count) => t("tileMore", { count }),
      }}
      rows={runs.map((run) => ({
        key: run.id,
        href: run.taskId
          ? `/tasks/${run.taskId}`
          : `/triggers/${run.triggerId}`,
        start: (
          <AgentAvatar
            agent={{ id: run.agentId, name: run.agentName ?? "" }}
            size="xs"
          />
        ),
        title: run.title,
        time: when(run.firesAt),
      }))}
    />
  );
}

const BLOCKS: Record<BlockName, (props: BlockProps) => React.ReactNode> = {
  attention: Attention,
  agents: Agents,
  spend: Spend,
  schedule: UpNext,
};

/** One of the platform's own tiles. */
export function BlockTile({
  block,
  children,
}: {
  block: BlockName;
  children: React.ReactNode;
}) {
  const t = useTranslations("DashboardPage");
  return (
    <Tile title={t(`tile.${block}`)} href={BLOCK_HREF[block]}>
      {children}
    </Tile>
  );
}

export function BlockBody({
  block,
  ...props
}: BlockProps & { block: BlockName }) {
  const Body = BLOCKS[block];
  return <Body {...props} />;
}
