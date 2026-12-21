/**
 * The connections table's columns as layout: the table (in `MyMCPsSection`)
 * and its loading skeleton both read them, so the two never drift apart.
 */
export type ConnectionColumnMeta = {
  accessor: "name" | "usedBy" | "state";
  /** Translation key in the `MCPServersPage` namespace. */
  labelKey: string;
  headerClassName?: string;
  /** Width/shape of the skeleton bar for this column while loading. */
  barClassName: string;
};

export const CONNECTION_COLUMNS: ConnectionColumnMeta[] = [
  {
    accessor: "name",
    labelKey: "table.name",
    headerClassName: "w-[36%]",
    barClassName: "h-4 w-40",
  },
  {
    accessor: "usedBy",
    labelKey: "table.usedBy",
    headerClassName: "w-[160px]",
    barClassName: "h-4 w-16",
  },
  {
    accessor: "state",
    labelKey: "table.state",
    barClassName: "h-4 w-48",
  },
];

/** Fixed widths: each group is its own table, and content-derived widths would
 * make the columns jump from one group to the next. */
export const CONNECTIONS_TABLE_CLASS = "table-fixed";

export function connectionColumn(accessor: ConnectionColumnMeta["accessor"]) {
  const column = CONNECTION_COLUMNS.find((c) => c.accessor === accessor);
  if (!column) throw new Error(`Unknown connections column: ${accessor}`);
  return column;
}
