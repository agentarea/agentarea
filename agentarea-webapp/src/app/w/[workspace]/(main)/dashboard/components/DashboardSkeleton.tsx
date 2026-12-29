import { TILE_GRID, TILE_SPAN } from "@/components/Tiles/Tile";
import { Skeleton } from "@/components/ui/skeleton";

export default function DashboardSkeleton() {
  return (
    <div className={TILE_GRID} aria-hidden="true">
      {(["medium", "medium", "medium", "medium"] as const).map((size, i) => (
        <div key={i} className={TILE_SPAN[size]}>
          <Skeleton className="h-full rounded-lg" />
        </div>
      ))}
    </div>
  );
}
