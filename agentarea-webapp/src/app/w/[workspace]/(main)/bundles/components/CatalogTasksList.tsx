import { getFormatter, getTranslations } from "next-intl/server";
import EmptyState from "@/components/EmptyState";
import GridAndTableViews from "@/components/GridAndTableViews/GridAndTableViews";
import SavedTasksScene from "@/components/illustrations/SavedTasksScene";
import SectionLoadError from "@/components/SectionLoadError";
import { Badge } from "@/components/ui/badge";
import Link from "@/components/WorkspaceLink";
import type { CatalogTask, RunCap } from "./catalog-tasks";
import { CatalogTaskRun } from "./CatalogTaskRun";

function bundleHref(task: CatalogTask): string {
  return `/explore?${new URLSearchParams({ type: "bundles", item: task.bundleItemId })}`;
}

/**
 * The catalog's tasks, each with the button that runs it. A card is not a
 * link: the run dialog renders in a portal, and its clicks would bubble to a
 * wrapping link; the bundle is linked by name instead.
 */
export default async function CatalogTasksList({
  tasks,
  query,
  viewMode,
  error,
}: {
  tasks: CatalogTask[];
  query: string;
  viewMode: "grid" | "table";
  error: string | null;
}) {
  const [t, format] = await Promise.all([
    getTranslations("CatalogPage.tasks"),
    getFormatter(),
  ]);
  if (error) return <SectionLoadError message={error} />;

  const money = (cap: RunCap | null) =>
    cap
      ? t("capShort", {
          cap: format.number(cap.amount, {
            style: "currency",
            currency: cap.currency,
          }),
        })
      : null;

  const from = (task: CatalogTask) => (
    <span className="truncate text-caption text-muted-foreground">
      <Link href={bundleHref(task)} className="hover:underline">
        {task.bundleTitle}
      </Link>
      {task.agentName ? ` · ${task.agentName}` : ""}
    </span>
  );

  const columns = [
    {
      header: t("name"),
      accessor: "name",
      render: (name: unknown, task?: CatalogTask) => (
        <div className="min-w-0">
          <div className="font-medium">{String(name)}</div>
          {task?.prompt && (
            <div className="mt-1 max-w-xl text-caption text-muted-foreground line-clamp-2">
              {task.prompt}
            </div>
          )}
        </div>
      ),
    },
    {
      header: t("bundle"),
      accessor: "bundleTitle",
      render: (_: unknown, task?: CatalogTask) => (task ? from(task) : null),
    },
    {
      header: t("price"),
      accessor: "runCap",
      render: (cap: unknown) => (
        <span className="whitespace-nowrap text-caption tabular-nums text-muted-foreground">
          {money(cap as RunCap | null) ?? t("paidAsItRunsShort")}
        </span>
      ),
    },
    {
      header: "",
      accessor: "id",
      cellClassName: "text-right",
      render: (_: unknown, task?: CatalogTask) =>
        task ? <CatalogTaskRun task={task} /> : null,
    },
  ];

  return (
    <GridAndTableViews
      viewMode={viewMode}
      data={tasks}
      columns={columns}
      // Rows stay inert, for the same reason cards are not links.
      rowHref={() => ""}
      cardClassName="flex flex-col gap-3 p-4"
      cardContent={(task: CatalogTask) => (
        <>
          <div className="min-w-0 space-y-1">
            <div className="font-medium leading-snug">{task.name}</div>
            {from(task)}
          </div>
          {task.prompt && (
            <p className="line-clamp-3 text-caption text-muted-foreground">
              {task.prompt}
            </p>
          )}
          <div className="mt-auto flex items-center justify-between gap-2 pt-1">
            <Badge variant="light" size="sm" className="tabular-nums">
              {money(task.runCap) ?? t("paidAsItRunsShort")}
            </Badge>
            <CatalogTaskRun task={task} />
          </div>
        </>
      )}
      emptyState={
        query.trim() ? (
          <EmptyState
            title={t("noMatchTitle")}
            description={t("noMatchDescription", { query: query.trim() })}
            variant="noMatches"
          />
        ) : (
          <EmptyState
            title={t("emptyTitle")}
            description={t("emptyDescription")}
            visual={<SavedTasksScene />}
          />
        )
      }
    />
  );
}
