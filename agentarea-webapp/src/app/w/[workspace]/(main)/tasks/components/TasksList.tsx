"use client";

import { useEffect } from "react";
import { useFormatter, useTranslations } from "next-intl";
import { AgentLink } from "@/components/AgentIdentity";
import GridAndTableViews from "@/components/GridAndTableViews/GridAndTableViews";
import { TableDateDisplay } from "@/components/Table/TableDateDisplay";
import { TaskItem } from "@/components/TaskItem";
import { useTaskPeek } from "@/components/TaskPeek/TaskPeekContext";
import { TaskSourceBadge } from "@/components/TaskSourceBadge";
import { TaskStatus } from "@/components/TaskStatus";
import { Hint } from "@/components/ui/hint";
import type { TaskWithAgent } from "@/lib/api";
import { CARD_GRID_WIDE } from "@/lib/collectionGrids";
import { formatDate, relativeTime } from "@/lib/dates";
import type { SourceType } from "@/lib/sourceTypes";
import { neighbourId } from "@/lib/task-peek";
import { taskColumnLayout, type TaskColumnKey } from "./taskColumns";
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

/** What stays of the table while a task is open beside it; the panel says the rest. */
const PEEK_COLUMNS: TaskColumnKey[] = ["status", "description", "created_at"];

/** When a task started, as a list reads it: "5 min. ago"; the exact time on hover. */
function CreatedAgo({ iso }: { iso: string }) {
  const format = useFormatter();
  const label = relativeTime(format, iso, new Date());
  if (!label) return <span className="text-caption text-muted-foreground">—</span>;
  return (
    <Hint label={formatDate(format, iso, "dateTime")}>
      <time
        dateTime={iso}
        suppressHydrationWarning
        className="text-caption text-muted-foreground"
      >
        {label}
      </time>
    </Hint>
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
  const peek = useTaskPeek();
  const selected = peek?.selected ?? null;
  const open = peek?.open;
  const beside =
    selected !== null && initialTasks.some((task) => task.id === selected);

  const setCompact = peek?.setCompact;
  useEffect(() => {
    setCompact?.(true);
    return () => setCompact?.(false);
  }, [setCompact]);

  // Up and down walk the list with a task open beside it.
  useEffect(() => {
    if (!beside || !selected || !open) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
      if (event.defaultPrevented || event.metaKey || event.ctrlKey) return;
      if (
        event.target instanceof HTMLElement &&
        event.target.closest(
          "input, textarea, select, [contenteditable=true], [data-task-peek], [role=dialog], [role=menu], [role=listbox], [role=radiogroup], [role=tablist]"
        )
      )
        return;
      const next = neighbourId(
        initialTasks.map((task) => task.id),
        selected,
        event.key === "ArrowDown" ? 1 : -1
      );
      if (!next) return;
      event.preventDefault();
      open(next);
      document
        .querySelector(`#workspace-main a[href$="/tasks/${next}"]`)
        ?.scrollIntoView({ block: "nearest" });
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [beside, selected, open, initialTasks]);

  const renderers: Record<
    TaskColumnKey,
    (value: never, row: TaskWithAgent) => React.ReactNode
  > = {
    status: (value: string, row: TaskWithAgent) => (
      <div className="flex flex-col gap-1">
        <TaskStatus status={value} size="default" caption="never" />
        {row.scheduled_at && <TableDateDisplay dateString={row.scheduled_at} />}
      </div>
    ),
    description: (value: string) => (
      <Hint label={value || undefined}>
        <p className="line-clamp-1 break-words text-compact leading-5 text-foreground">
          {value || t("noDescription")}
        </p>
      </Hint>
    ),
    agent_name: (value: string, row: TaskWithAgent) => (
      <AgentLink
        agent={{ id: row.agent_id, name: value || "Unknown Agent" }}
        size="xs"
        nameClassName="text-caption font-normal"
      />
    ),
    // One column, not two: where a task came from and who it belongs to are
    // the same question asked of different task kinds. A task nobody
    // automated renders as its person; an automated one keeps its badge and
    // carries the owner in the tooltip.
    parameters: (value: TaskWithAgent["parameters"], row: TaskWithAgent) => (
      <TaskSourceBadge
        parameters={value}
        createdBy={row.created_by}
        originType={row.provenance?.origin_type}
        principalNames={principalNames}
        sourceTypes={sourceTypes}
      />
    ),
    end_user_id: (value: string | null | undefined) => (
      <Hint label={value ?? undefined}>
        <span className="block truncate text-caption text-foreground">
          {value || "—"}
        </span>
      </Hint>
    ),
    total_cost: (value: string | number | null | undefined) => {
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
    created_at: (value: string) => <CreatedAgo iso={value} />,
  };

  const taskColumns = taskColumnLayout(t, {
    showAgent,
    showEndUser: initialTasks.some((task) => task.end_user_id),
  })
    .filter((column) => !beside || PEEK_COLUMNS.includes(column.accessor))
    .map(({ barClassName: _bar, ...column }) => ({
    ...column,
    rowLink: column.accessor === "description",
    render: renderers[column.accessor] as (
      value: unknown,
      row?: TaskWithAgent
    ) => React.ReactNode,
  }));

  return (
    <TaskCostProvider>
      <GridAndTableViews
        viewMode={viewMode}
        data={initialTasks}
        columns={taskColumns}
        rowHref={(task) => `/tasks/${task.id}`}
        rowProps={(task) =>
          task.id === selected
            ? {
                "aria-current": true,
                className: "bg-primary/10 hover:bg-primary/10",
              }
            : {}
        }
        wrapCardContent={false}
        gridClassName={CARD_GRID_WIDE}
        emptyState={null}
        cardContent={(task) => (
          <TaskItem
            task={task}
            showAgentName={showAgent}
            selected={task.id === selected}
          />
        )}
      />
    </TaskCostProvider>
  );
}
