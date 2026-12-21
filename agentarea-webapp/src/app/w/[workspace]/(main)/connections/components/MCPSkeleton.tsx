import {
  CollectionSkeleton,
  LinkedCardSkeleton,
  type SkeletonColumn,
} from "@/components/Skeleton";
import { CARD_GRID_DENSE } from "@/lib/collectionGrids";
import {
  CONNECTION_COLUMNS,
  CONNECTIONS_TABLE_CLASS,
} from "./connectionColumns";

// MCPInstanceCard / OpenAPIConnectionCard: icon + status/type subtitle, no body.
function MCPCardSkeleton() {
  return <LinkedCardSkeleton icon subtitle />;
}

/** The connections table's columns, headers and widths, without data. */
export function mcpSkeletonColumns(
  t: (key: string) => string
): SkeletonColumn[] {
  return CONNECTION_COLUMNS.map((column) => ({
    header: t(column.labelKey),
    headerClassName: column.headerClassName,
    barClassName: column.barClassName,
  }));
}

interface MCPSkeletonProps {
  viewMode?: string;
  columns: SkeletonColumn[];
}

export default function MCPSkeleton({ viewMode, columns }: MCPSkeletonProps) {
  return (
    <div className="py-1">
      <CollectionSkeleton
        viewMode={viewMode}
        columns={columns}
        rows={8}
        tableClassName={CONNECTIONS_TABLE_CLASS}
        gridClassName={CARD_GRID_DENSE}
        count={10}
        Card={MCPCardSkeleton}
      />
    </div>
  );
}
