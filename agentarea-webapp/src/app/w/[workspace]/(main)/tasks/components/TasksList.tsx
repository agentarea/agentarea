"use client";

import { useLocale, useTranslations } from "next-intl";
import { AgentLink } from "@/components/AgentIdentity";
import GridAndTableViews from "@/components/GridAndTableViews/GridAndTableViews";
import { TableDateDisplay } from "@/components/Table/TableDateDisplay";
import { TaskItem } from "@/components/TaskItem";
import { TaskSourceBadge } from "@/components/TaskSourceBadge";
import { TaskStatus } from "@/components/TaskStatus";
import type { TaskWithAgent } from "@/lib/api";
import { CARD_GRID_WIDE } from "@/lib/collectionGrids";
import { relativeTime } from "@/lib/relativeTime";
import type { SourceType } from "@/lib/sourceTypes";
import TaskCostDisplay, { TaskCostProvider } from "./TaskCostDisplay";

interface TasksListProps {
  initialTasks: TaskWithAgent[];
  viewMode?: string;
  /** Names and draws the channel each task came from. */
  sourceTypes?: SourceType[];
  /**
   * Principal id -> display name, resolved by the caller via GET /v1/principals:
   * each task's creator, plus any principal its source names. An id missing from
   * the map is one nothing could resolve, and is rendered as unknown rather than
   * as the id.
   */
  principalNames?: Record<string, string>;
  /**
   * Drop the agent column. Set on agent-scoped listings, where every row names
   * the same agent the page is already about.
   */
  showAgent?: boolean;
}

/** When a task started, as a list reads it: "5 min. ago"; the exact time on hover. */
function CreatedAgo({ iso }: { iso: string }) {
  const locale = useLocale();
  const label = relativeTime(iso, new Date(), locale);
  if (!label) return <span className="text-caption text-muted-foreground">—</span>;
  return (
    <time
      dateTime={iso}
      title={new Date(iso).toLocaleString(locale)}
      suppressHydrationWarning
      className="text-caption text-muted-foreground"
    >
      {label}
    </time>
  );
}

export default function TasksList({
  initialTasks,
  viewMode = "table",
  sourceTypes = [],
  principalNames = {},
  showAgent = true,
}: TasksListProps) {
  const t = useTranslations("TasksPage");

  const taskColumns = [
    {
      accessor: "status",
      // The glyph says it; a caption would only widen the column.
      header: <span className="sr-only">{t("statusLabel")}</span>,
      headerClassName: "w-0 whitespace-nowrap",
      cellClassName: "w-0 whitespace-nowrap",
      render: (value: string, row: TaskWithAgent) => (
        <div className="flex flex-col gap-1">
          <TaskStatus status={value} size="default" caption="never" />
          {row.scheduled_at && (
            <TableDateDisplay dateString={row.scheduled_at} />
          )}
        </div>
      ),
    },
    {
      accessor: "description",
      header: t("description"),
      headerClassName: "w-auto",
      cellClassName: "min-w-0 md:max-w-[460px]",
      rowLink: true,
      render: (value: string) => (
        <p
          className="line-clamp-1 break-words text-compact text-foreground"
          title={value || undefined}
        >
          {value || t("noDescription")}
        </p>
      ),
    },
    ...(showAgent
      ? [
          {
            accessor: "agent_name",
            header: t("agent"),
            headerClassName: "hidden w-[190px] md:table-cell",
            cellClassName: "hidden w-[190px] max-w-[190px] md:table-cell",
            render: (value: string, row: TaskWithAgent) => (
              <AgentLink
                agent={{ id: row.agent_id, name: value || "Unknown Agent" }}
                size="xs"
                nameClassName="text-caption font-normal"
              />
            ),
          },
        ]
      : []),
    {
      accessor: "parameters",
      header: t("source"),
      headerClassName: "hidden w-[180px] md:table-cell",
      cellClassName: "hidden w-[180px] max-w-[180px] md:table-cell",
      // One column, not two: where a task came from and who it belongs to are
      // the same question asked of different task kinds. A task nobody
      // automated renders as its person; an automated one keeps its badge and
      // carries the owner in the tooltip.
      render: (value: TaskWithAgent["parameters"], row: TaskWithAgent) => (
        <TaskSourceBadge
          parameters={value}
          createdBy={row.created_by}
          principalNames={principalNames}
          sourceTypes={sourceTypes}
        />
      ),
    },
    ...(initialTasks.some((task) => task.end_user_id)
      ? [
          {
            accessor: "end_user_id",
            header: t("endUser"),
            headerClassName: "hidden w-[140px] md:table-cell",
            cellClassName: "hidden w-[140px] max-w-[140px] md:table-cell",
            render: (value: string | null | undefined) => (
              <span
                className="block truncate text-caption text-foreground"
                title={value ?? undefined}
              >
                {value || "—"}
              </span>
            ),
          },
        ]
      : []),
    {
      accessor: "total_cost",
      header: t("cost"),
      headerClassName: "hidden w-[110px] text-right md:table-cell",
      cellClassName: "hidden text-right md:table-cell",
      render: (value: string | number | null | undefined) => {
        const num = value != null ? Number(value) : null;
        return (
          <div className="font-mono text-caption tabular-nums text-muted-foreground">
            {num != null && !isNaN(num) ? (
              <TaskCostDisplay amount={num} />
            ) : (
              <span>—</span>
            )}
          </div>
        );
      },
    },
    {
      accessor: "created_at",
      header: t("created"),
      headerClassName: "hidden w-[150px] md:table-cell",
      cellClassName: "hidden whitespace-nowrap md:table-cell",
      render: (value: string) => <CreatedAgo iso={value} />,
    },
  ];

  return (
    <TaskCostProvider>
      <GridAndTableViews
        viewMode={viewMode}
        data={initialTasks}
        columns={taskColumns}
        rowHref={(task) => `/tasks/${task.id}`}
        wrapCardContent={false}
        gridClassName={CARD_GRID_WIDE}
        emptyState={null}
        cardContent={(task) => (
          <TaskItem task={task} showAgentName={showAgent} />
        )}
      />
    </TaskCostProvider>
  );
}
