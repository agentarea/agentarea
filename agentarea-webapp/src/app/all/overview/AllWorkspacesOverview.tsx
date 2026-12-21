import { getFormatter, getLocale, getTranslations } from "next-intl/server";
import EmptyState from "@/components/EmptyState";
import RetryEmptyState from "@/components/EmptyState/RetryEmptyState";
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
  PORTFOLIO_STATE_KIND,
  summarizeWorkspace,
  type WorkspaceSummary,
} from "./portfolio";

type Row = {
  id: string;
  workspace: Workspace;
  /** Null when its dashboard could not be read. */
  summary: WorkspaceSummary | null;
};

function NumberCell({ value, alarm }: { value: number; alarm?: boolean }) {
  if (value === 0) return <span className="text-muted-foreground">—</span>;
  return (
    <span className={alarm ? "text-red-600 dark:text-red-400" : undefined}>
      {value}
    </span>
  );
}

/** Every workspace as one row: how it stands, what waits on you, what it costs. */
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
  const rows: Row[] = await Promise.all(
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
  if (rows.every((row) => row.summary === null)) {
    return <RetryEmptyState title={t("loadFailed")} />;
  }

  const currency = pricing.ok ? pricing.currency : null;
  const money = (v: number) => formatMoney(v, currency, locale);
  const href = (row: Row, section = "") =>
    `${ALL_WORKSPACES_PATH}/workspaces/${encodeURIComponent(row.workspace.slug)}${section}`;
  const missing = <span className="text-muted-foreground">—</span>;

  const columns = [
    {
      accessor: "workspace",
      header: t("business"),
      rowLink: true,
      cellClassName: "max-w-[260px]",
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
      cellClassName: "whitespace-nowrap",
      render: (_: unknown, row?: Row) => {
        if (!row?.summary) {
          return (
            <span className="inline-flex items-center gap-2 text-muted-foreground">
              <StatusIndicator kind="draft" size="sm" aria-hidden />
              {t("stateUnknown")}
            </span>
          );
        }
        const label = t(`stateLabel.${row.summary.state}`);
        return (
          <span className="inline-flex items-center gap-2">
            <StatusIndicator
              kind={PORTFOLIO_STATE_KIND[row.summary.state]}
              size="sm"
              aria-hidden
            />
            {label}
          </span>
        );
      },
    },
    {
      accessor: "running",
      header: t("runningNow"),
      headerClassName: "text-right",
      cellClassName: "text-right tabular-nums",
      render: (_: unknown, row?: Row) =>
        row?.summary ? <NumberCell value={row.summary.running} /> : missing,
    },
    {
      accessor: "waiting",
      header: t("needsYou"),
      headerClassName: "text-right",
      cellClassName: "text-right tabular-nums",
      render: (_: unknown, row?: Row) =>
        row?.summary && row.summary.waiting > 0 ? (
          <Link
            href={href(row, "/inbox")}
            className="font-medium text-foreground underline-offset-2 hover:underline"
          >
            {row.summary.waiting}
          </Link>
        ) : (
          missing
        ),
    },
    {
      accessor: "failures",
      header: t("failures24h"),
      headerClassName: "text-right",
      cellClassName: "text-right tabular-nums",
      render: (_: unknown, row?: Row) =>
        row?.summary ? (
          <NumberCell value={row.summary.failures} alarm />
        ) : (
          missing
        ),
    },
    {
      accessor: "broken",
      header: t("broken"),
      headerClassName: "hidden text-right lg:table-cell",
      cellClassName: "hidden text-right tabular-nums lg:table-cell",
      render: (_: unknown, row?: Row) =>
        row?.summary ? <NumberCell value={row.summary.broken} /> : missing,
    },
    {
      accessor: "lastFinishedAt",
      header: t("lastResult"),
      headerClassName: "hidden md:table-cell",
      cellClassName:
        "hidden whitespace-nowrap text-muted-foreground md:table-cell",
      render: (_: unknown, row?: Row) =>
        row?.summary?.lastFinishedAt
          ? relativeTime(format, row.summary.lastFinishedAt, now)
          : missing,
    },
    {
      accessor: "spendMtd",
      header: t("spendMtd"),
      headerClassName: "text-right",
      cellClassName: "text-right tabular-nums",
      render: (_: unknown, row?: Row) =>
        row?.summary ? money(row.summary.spendMtd) : missing,
    },
    {
      accessor: "projectedEom",
      header: t("projectedEom"),
      headerClassName: "hidden text-right md:table-cell",
      cellClassName:
        "hidden text-right tabular-nums text-muted-foreground md:table-cell",
      render: (_: unknown, row?: Row) =>
        row?.summary?.projectedEom != null
          ? money(row.summary.projectedEom)
          : missing,
    },
  ];

  return (
    <div className="px-10 py-6">
      <Table data={rows} columns={columns} rowHref={(row) => href(row)} />
    </div>
  );
}
