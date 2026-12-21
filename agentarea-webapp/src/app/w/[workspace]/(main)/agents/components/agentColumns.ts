/**
 * Shared layout metadata for the agents list. Both the real `Table` (in
 * `AgentsList`) and the loading `TableSkeleton` (in `AgentsSkeleton`) derive
 * from this, so the header labels, order, and cell widths can never drift apart.
 *
 * Only layout-relevant fields live here — the actual cell `render` functions
 * stay in `AgentsList`, keyed by `accessor`.
 */
export type AgentColumnMeta = {
  accessor: string;
  /** Translation key in the `AgentsPage` namespace. */
  labelKey: string;
  /** The column's width, set on the header: the table is fixed, so content never moves it. */
  widthClassName?: string;
  /** Hidden below `md`: the phone list keeps the name and the last run. */
  hideOnMobile?: boolean;
  cellClassName?: string;
  /** Width/shape of the skeleton bar for this column while loading. */
  barClassName?: string;
};

export const AGENT_COLUMNS: AgentColumnMeta[] = [
  {
    accessor: "name",
    labelKey: "name",
    widthClassName: "md:w-[28%]",
    barClassName: "h-4 w-32",
  },
  {
    accessor: "description",
    hideOnMobile: true,
    labelKey: "description",
    barClassName: "h-3 w-48",
  },
  {
    accessor: "model_info",
    hideOnMobile: true,
    labelKey: "model",
    widthClassName: "w-[180px]",
    barClassName: "h-5 w-24 rounded-full",
  },
  {
    accessor: "last_task",
    labelKey: "lastTask",
    widthClassName: "w-[130px]",
    barClassName: "h-4 w-20",
  },
  {
    accessor: "inbound",
    hideOnMobile: true,
    labelKey: "inbound",
    widthClassName: "w-[150px]",
    barClassName: "h-4 w-20",
  },
  {
    accessor: "tools",
    hideOnMobile: true,
    labelKey: "connections",
    widthClassName: "w-[150px]",
    barClassName: "h-6 w-24",
  },
];

/**
 * Fixed layout: widths come from the header alone, so the skeleton, the first
 * paint and the rows filled in later all draw the same columns.
 */
export const AGENTS_TABLE_CLASS = "table-fixed";

/** Header and cell classes of a column, as the table and its skeleton lay it out. */
export function agentColumnLayout(column: AgentColumnMeta): {
  headerClassName?: string;
  cellClassName?: string;
} {
  const hidden = column.hideOnMobile ? "hidden md:table-cell" : undefined;
  return {
    headerClassName:
      [column.widthClassName, hidden].filter(Boolean).join(" ") || undefined,
    cellClassName:
      [column.cellClassName, hidden].filter(Boolean).join(" ") || undefined,
  };
}

/** Grid classes shared by the real agents grid and its skeleton. */
export { CARD_GRID_WIDE as AGENTS_GRID_CLASS } from "@/lib/collectionGrids";
