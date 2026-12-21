import type { ReactNode } from "react";

export type TaskColumnKey =
  | "status"
  | "description"
  | "agent_name"
  | "parameters"
  | "end_user_id"
  | "total_cost"
  | "created_at";

export type TaskColumnLayout = {
  accessor: TaskColumnKey;
  header: ReactNode;
  headerClassName?: string;
  cellClassName?: string;
  /** Width/shape of the skeleton bar for this column while loading. */
  barClassName: string;
};

/**
 * The tasks table's columns as layout: `TasksList` adds the cells, the loading
 * skeletons draw them empty, so the two show the same table.
 */
export function taskColumnLayout(
  t: (key: string) => string,
  {
    showAgent = true,
    showEndUser = false,
  }: { showAgent?: boolean; showEndUser?: boolean } = {}
): TaskColumnLayout[] {
  const columns: (TaskColumnLayout | false)[] = [
    {
      accessor: "status",
      // The glyph says it; a caption would only widen the column.
      header: <span className="sr-only">{t("statusLabel")}</span>,
      headerClassName: "w-0 whitespace-nowrap",
      cellClassName: "w-0 whitespace-nowrap",
      barClassName: "h-4 w-4 rounded-full",
    },
    {
      accessor: "description",
      header: t("description"),
      headerClassName: "w-auto",
      cellClassName: "min-w-0 md:max-w-[460px]",
      barClassName: "h-4 w-64",
    },
    showAgent && {
      accessor: "agent_name",
      header: t("agent"),
      headerClassName: "hidden w-[190px] md:table-cell",
      cellClassName: "hidden w-[190px] max-w-[190px] md:table-cell",
      barClassName: "h-4 w-28",
    },
    {
      accessor: "parameters",
      header: t("source"),
      headerClassName: "hidden w-[180px] md:table-cell",
      cellClassName: "hidden w-[180px] max-w-[180px] md:table-cell",
      barClassName: "h-4 w-24",
    },
    showEndUser && {
      accessor: "end_user_id",
      header: t("endUser"),
      headerClassName: "hidden w-[140px] md:table-cell",
      cellClassName: "hidden w-[140px] max-w-[140px] md:table-cell",
      barClassName: "h-4 w-20",
    },
    {
      accessor: "total_cost",
      header: t("cost"),
      headerClassName: "hidden w-[110px] text-right md:table-cell",
      cellClassName: "hidden text-right md:table-cell",
      barClassName: "ml-auto h-4 w-12",
    },
    {
      accessor: "created_at",
      header: t("created"),
      headerClassName: "hidden w-[150px] md:table-cell",
      cellClassName: "hidden whitespace-nowrap md:table-cell",
      barClassName: "h-4 w-20",
    },
  ];
  return columns.filter((column): column is TaskColumnLayout => !!column);
}
