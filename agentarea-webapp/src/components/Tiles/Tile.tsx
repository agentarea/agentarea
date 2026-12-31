import type { ReactNode } from "react";
import { Skeleton } from "@/components/ui/skeleton";
import Link from "@/components/WorkspaceLink";
import type { TileSize } from "@/lib/apps/mcp/tools";
import { cn } from "@/lib/utils";

/** The grid tiles sit in: four columns, two on a phone, in rows of one height. */
export const TILE_GRID =
  "grid grid-flow-row-dense auto-rows-[176px] grid-cols-2 gap-3 lg:grid-cols-4";

export const TILE_SPAN: Record<TileSize, string> = {
  small: "col-span-1",
  medium: "col-span-2",
  large: "col-span-2 row-span-2",
};

/** A tile: its title, which leads to what it is about, and what it shows. */
export function Tile({
  title,
  size,
  href,
  note,
  children,
}: {
  title: string;
  size: TileSize;
  href: string;
  /** Beside the title: a count, or whose it is. */
  note?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="flex h-full min-w-0 flex-col overflow-hidden rounded-md border border-border bg-card card-shadow">
      <Link
        href={href}
        className={cn(
          "group flex shrink-0 items-baseline gap-2 pb-1 pl-4 pt-3 text-caption text-muted-foreground",
          // Room for the logos of what the tile reads.
          size === "small" ? "pr-9" : "pr-28"
        )}
      >
        <h2 className="truncate text-control text-foreground group-hover:text-link">
          {title}
        </h2>
        {note != null && (
          <span className="shrink-0 truncate tabular-nums">{note}</span>
        )}
      </Link>
      <div className="flex min-h-0 flex-1 flex-col">{children}</div>
    </section>
  );
}

export function TileSkeleton() {
  return (
    <div className="flex flex-col gap-2.5 px-4 py-2" aria-hidden="true">
      <Skeleton className="h-5 w-1/3" />
      <Skeleton className="h-3.5 w-4/5" />
      <Skeleton className="h-3.5 w-3/5" />
    </div>
  );
}
