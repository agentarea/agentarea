import { Suspense } from "react";
import { getFormatter, getLocale, getTranslations } from "next-intl/server";
import {
  Activity,
  BarChart3,
  Inbox,
  TriangleAlert,
  Wallet,
} from "lucide-react";
import { SparkBars } from "@/components/charts/SparkBars";
import { TaskOutcomesChart } from "@/components/charts/TaskOutcomesChart";
import EmptyState from "@/components/EmptyState";
import RetryEmptyState from "@/components/EmptyState/RetryEmptyState";
import {
  SectionCard,
  SectionCardHead,
  Stat,
  StatStrip,
} from "@/components/Overview/OverviewCard";
import { PinnedTiles } from "@/components/PinnedTiles/PinnedTiles";
import Table from "@/components/Table/Table";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { WorkspaceIcon } from "@/components/WorkspaceIcon";
import Link from "@/components/WorkspaceLink";
import { getDashboard, getPricingCurrency } from "@/lib/api-dashboard";
import { relativeTime } from "@/lib/dates";
import { formatMoney } from "@/lib/money";
import { getWorkspaces } from "@/lib/workspace-context";
import { ALL_WORKSPACES_PATH } from "@/lib/workspace-routes";
import type { Workspace } from "@/lib/workspaces";
import {
  byAttention,
  notableWeekChange,
  PORTFOLIO_STATE_KIND,
  summarizeWorkspace,
  totalByDay,
  totalTasksByDay,
  type WorkspaceSummary,
} from "./portfolio";

type Row = {
  id: string;
  workspace: Workspace;
  /** Null when its dashboard could not be read. */
  summary: WorkspaceSummary | null;
};

/** Names shown in a tile before "and N more". */
const NAMES = 2;

/**
 * Every workspace at a glance: the totals, tasks by day, then a row each, the
 * ones that need a look first.
 */
export async function AllWorkspacesOverview() {
  const [t, locale, format, workspaces, pricing] = await Promise.all([
    getTranslations("AllWorkspacesPage"),
    getLocale(),
    getFormatter(),
    getWorkspaces(),
    getPricingCurrency(),
  ]);
  if (workspaces.length === 0) {
    return (
      <EmptyState
        title={t("overviewEmpty")}
        description={t("overviewEmptyDescription")}
        iconsType="tasks"
      />
    );
  }

  const now = new Date();
  const loaded: Row[] = await Promise.all(
    workspaces.map(async (workspace) => {
      const res = await getDashboard(workspace.slug).catch((e: unknown) => ({
        data: undefined,
        error: e,
      }));
      if (res.error || !res.data) {
        console.error(
          "Failed to load the dashboard of a workspace for the overview",
          workspace.slug,
          res.error
        );
        return { id: workspace.id, workspace, summary: null };
      }
      return {
        id: workspace.id,
        workspace,
        summary: summarizeWorkspace(res.data, now),
      };
    })
  );
  const rows = loaded.sort((a, b) => byAttention(a.summary, b.summary));
  if (rows.every((row) => row.summary === null)) {
    return <RetryEmptyState title={t("loadFailed")} />;
  }

  const currency = pricing.ok ? pricing.currency : null;
  const money = (v: number) => formatMoney(v, currency, locale);
  const href = (row: Row, section = "") =>
    `${ALL_WORKSPACES_PATH}/workspaces/${encodeURIComponent(row.workspace.slug)}${section}`;
  const missing = <span className="text-muted-foreground">—</span>;
  const day = (iso: string) =>
    format.dateTime(new Date(`${iso}T00:00:00Z`), {
      day: "numeric",
      month: "short",
      timeZone: "UTC",
    });

  const summaries = rows.flatMap((row) => (row.summary ? [row.summary] : []));
  const total = (pick: (s: WorkspaceSummary) => number) =>
    summaries.reduce((all, summary) => all + pick(summary), 0);
  /** "Constract, AA Docs and 2 more": the workspaces a tile's figure comes from. */
  const names = (match: (s: WorkspaceSummary) => boolean) => {
    const found = rows.flatMap((row) =>
      row.summary && match(row.summary) ? [row.workspace.name] : []
    );
    const shown = found.slice(0, NAMES).join(", ");
    return found.length > NAMES
      ? t("andMore", { names: shown, count: found.length - NAMES })
      : shown;
  };
  const waiting = total((s) => s.waiting);
  const failures = total((s) => s.failures);
  const idle = summaries.filter((s) => s.state === "idle").length;
  const projected = total((s) => s.projectedEom ?? s.spendMtd);
  const spent = total((s) => s.spendMtd);
  const busiestDay = Math.max(
    ...summaries.flatMap((s) => s.tasks.map((d) => d.done + d.failed)),
    0
  );
  const percent = (value: number, signDisplay?: "exceptZero") =>
    // A share that rounds to nothing is "<1%", not zero.
    !signDisplay && value > 0 && value < 0.01
      ? `<${format.number(0.01, { style: "percent" })}`
      : format.number(value, {
          style: "percent",
          maximumFractionDigits: 0,
          signDisplay,
        });
  const spendByDay = totalByDay(summaries.map((s) => s.daily));
  const tasksByDay = totalTasksByDay(summaries.map((s) => s.tasks));
  const ended = tasksByDay.reduce(
    (all, d) => ({ done: all.done + d.done, failed: all.failed + d.failed }),
    { done: 0, failed: 0 }
  );

  const columns = [
    {
      accessor: "workspace",
      header: t("business"),
      rowLink: true,
      cellClassName: "max-w-[240px]",
      render: (_: unknown, row?: Row) =>
        row && (
          <span className="flex min-w-0 items-center gap-2.5">
            <WorkspaceIcon workspace={row.workspace} size={20} />
            <span className="truncate font-medium">{row.workspace.name}</span>
          </span>
        ),
    },
    {
      accessor: "state",
      header: t("state"),
      render: (_: unknown, row?: Row) => {
        if (!row?.summary) {
          return (
            <span className="inline-flex items-center gap-2 text-muted-foreground">
              <StatusIndicator kind="draft" size="sm" aria-hidden />
              {t("stateUnknown")}
            </span>
          );
        }
        const { state, failures, waiting, broken, running } = row.summary;
        const reasons = [
          failures > 0 && (
            <span key="failures" className="font-medium text-status-danger">
              {t("reasonFailures", { count: failures })}
            </span>
          ),
          waiting > 0 && (
            <Link
              key="waiting"
              href={href(row, "/inbox")}
              className="font-medium underline-offset-2 hover:underline"
            >
              {t("reasonWaiting", { count: waiting })}
            </Link>
          ),
          broken > 0 && (
            <span key="broken">{t("reasonBroken", { count: broken })}</span>
          ),
          running > 0 && (
            <span key="running" className="text-muted-foreground">
              {t("reasonRunning", { count: running })}
            </span>
          ),
        ].filter(Boolean);
        return (
          <span className="inline-flex items-center gap-2">
            <StatusIndicator
              kind={PORTFOLIO_STATE_KIND[state]}
              size="sm"
              aria-label={t(`stateLabel.${state}`)}
              title={t(`stateLabel.${state}`)}
            />
            {reasons.length > 0 ? (
              <span className="flex flex-wrap gap-x-3">{reasons}</span>
            ) : (
              <span className="text-muted-foreground">
                {t(`stateLabel.${state}`)}
              </span>
            )}
          </span>
        );
      },
    },
    {
      accessor: "trend",
      header: t("trend"),
      headerClassName: "hidden md:table-cell",
      cellClassName: "hidden whitespace-nowrap md:table-cell",
      render: (_: unknown, row?: Row) =>
        row?.summary && row.summary.tasks.some((d) => d.done + d.failed > 0) ? (
          <SparkBars
            label={t("trend")}
            max={busiestDay}
            points={row.summary.tasks.map(({ date, done, failed }) => ({
              done,
              failed,
              title: `${day(date)}: ${t("dayTasks", { done, failed })}`,
            }))}
          />
        ) : (
          missing
        ),
    },
    {
      accessor: "spendMtd",
      header: t("spendMtd"),
      headerClassName: "text-right",
      cellClassName: "whitespace-nowrap text-right tabular-nums",
      render: (_: unknown, row?: Row) => {
        if (!row?.summary) return missing;
        const { spendMtd, daily } = row.summary;
        if (spendMtd === 0) return missing;
        const change = notableWeekChange(daily, spendByDay);
        return (
          <>
            <span className="block">{money(spendMtd)}</span>
            {summaries.length > 1 && (
              <span className="block text-meta text-muted-foreground">
                {t("shareOfAll", { share: percent(spendMtd / spent) })}
              </span>
            )}
            {change !== null && (
              <span className="block text-meta">
                {t("weekChange", {
                  change: percent(change - 1, "exceptZero"),
                })}
              </span>
            )}
          </>
        );
      },
    },
    {
      accessor: "lastFinishedAt",
      header: t("lastResult"),
      headerClassName: "hidden lg:table-cell",
      cellClassName:
        "hidden whitespace-nowrap text-muted-foreground lg:table-cell",
      render: (_: unknown, row?: Row) =>
        row?.summary?.lastFinishedAt
          ? relativeTime(format, row.summary.lastFinishedAt, now)
          : missing,
    },
  ];

  return (
    <div className="px-4 py-6 md:px-10">
      <StatStrip>
        <Stat
          icon={<Inbox />}
          label={t("needsYou")}
          value={waiting}
          sub={
            waiting > 0 ? (
              <Link
                href={`${ALL_WORKSPACES_PATH}/inbox`}
                className="underline-offset-2 hover:underline"
              >
                {names((s) => s.waiting > 0)}
              </Link>
            ) : (
              t("nobodyWaits")
            )
          }
        />
        <Stat
          icon={<TriangleAlert />}
          label={t("failures24h")}
          value={failures}
          sub={failures > 0 ? names((s) => s.failures > 0) : t("noFailures")}
          subTone={failures > 0 ? "down" : "muted"}
        />
        <Stat
          icon={<Activity />}
          label={t("works")}
          value={summaries.length - idle}
          unit={t("worksOf", { count: summaries.length })}
          sub={
            idle > 0
              ? t("quiet", { names: names((s) => s.state === "idle") })
              : t("allWork")
          }
        />
        <Stat
          icon={<Wallet />}
          label={t("spendMtd")}
          value={money(spent)}
          sub={t("projected", { amount: money(projected) })}
        />
      </StatStrip>

      <Suspense fallback={null}>
        <PinnedTiles
          place="overview"
          workspaces={rows.map((row) => row.workspace)}
          className="mb-4"
        />
      </Suspense>

      {ended.done + ended.failed > 0 && (
        <SectionCard className="mb-4">
          <SectionCardHead icon={<BarChart3 />} title={t("dailyTitle")} />
          <div className="flex gap-4 px-[15px] pt-3 text-caption text-muted-foreground">
            {(
              [
                ["tasksDone", ended.done, "bg-chart-1"],
                ["tasksFailed", ended.failed, "bg-status-danger"],
              ] as const
            ).map(([label, count, color]) => (
              <span key={label} className="flex items-center gap-1.5">
                <span className={`h-2 w-2 rounded-sm ${color}`} />
                {t(label)}
                <span className="tabular-nums text-foreground">
                  {format.number(count)}
                </span>
              </span>
            ))}
          </div>
          <div className="py-2 pr-2">
            <TaskOutcomesChart
              data={tasksByDay}
              height={150}
              locale={locale}
              labels={{ done: t("tasksDone"), failed: t("tasksFailed") }}
            />
          </div>
        </SectionCard>
      )}

      <Table data={rows} columns={columns} rowHref={(row) => href(row)} />
    </div>
  );
}
