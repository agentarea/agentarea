import type { ReactNode } from "react";
import PeekLink from "@/components/TaskPeek/PeekLink";
import { Skeleton } from "@/components/ui/skeleton";
import Link from "@/components/WorkspaceLink";
import type { TileSize } from "@/lib/apps/mcp/tools";
import { cn } from "@/lib/utils";

/** The grid tiles sit in: four columns, two on a phone, in rows of one height. */
export const TILE_GRID =
  "grid grid-flow-row-dense auto-rows-[172px] grid-cols-2 gap-3 lg:grid-cols-4";

export const TILE_SPAN: Record<TileSize, string> = {
  small: "col-span-1",
  medium: "col-span-2",
  large: "col-span-2 row-span-2",
};

/** How many rows of a list fit under a tile's title. */
export const TILE_ROWS: Record<TileSize, number> = {
  small: 1,
  medium: 4,
  large: 9,
};

/** A tile: its title, which leads to what it is about, and what it shows. */
export function Tile({
  title,
  href,
  note,
  children,
}: {
  title: string;
  href: string;
  /** Beside the title: a count, or whose it is. */
  note?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="flex h-full min-w-0 flex-col overflow-hidden rounded-lg border border-border/80 bg-card">
      <Link
        href={href}
        className="flex shrink-0 items-baseline gap-2 px-3.5 pb-1 pt-2.5 text-caption text-muted-foreground transition-colors hover:text-foreground"
      >
        <h2 className="truncate text-caption font-semibold">{title}</h2>
        {note != null && (
          <span className="shrink-0 truncate tabular-nums">{note}</span>
        )}
      </Link>
      <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
        {children}
      </div>
    </section>
  );
}

export function TileSkeleton() {
  return (
    <div className="flex flex-col gap-2.5 px-3.5 py-2" aria-hidden="true">
      <Skeleton className="h-5 w-1/3" />
      <Skeleton className="h-3.5 w-4/5" />
      <Skeleton className="h-3.5 w-3/5" />
    </div>
  );
}

/** One number and what it is compared with. */
export function TileNumber({
  value,
  children,
}: {
  value: ReactNode;
  children?: ReactNode;
}) {
  return (
    <div className="min-w-0 px-3.5 pb-3 pt-1">
      <div className="truncate text-page-title tabular-nums tracking-[-0.03em]">
        {value}
      </div>
      <div className="mt-0.5 text-caption text-muted-foreground">
        {children}
      </div>
    </div>
  );
}

export type TileRow = {
  key: string;
  href: string;
  start: ReactNode;
  title: string;
  count?: number;
  detail?: ReactNode;
  time?: string | null;
};

/** As many rows as the tile holds, and how many more there are. */
export function TileRows({
  rows,
  size,
  more,
}: {
  rows: TileRow[];
  size: TileSize;
  /** What the last line says about the rows that did not fit, and where they are. */
  more: { href: string; label: (count: number) => string };
}) {
  const room = TILE_ROWS[size];
  const shown = rows.length > room ? rows.slice(0, room - 1) : rows;
  return (
    <div>
      {shown.map(({ key, href, start, title, count, detail, time }) => (
        <PeekLink
          key={key}
          href={href}
          className="flex h-8 min-w-0 items-center gap-2 px-3.5 text-compact transition-colors hover:bg-muted/60"
        >
          <span className="flex w-5 shrink-0 justify-center">{start}</span>
          <span className="min-w-0 flex-1 truncate font-medium">
            {title}
            {count != null && count > 1 && (
              <span className="ml-1.5 text-caption tabular-nums text-muted-foreground">
                ×{count}
              </span>
            )}
          </span>
          {detail && (
            <span className="hidden min-w-0 max-w-[45%] shrink-0 truncate text-caption text-muted-foreground sm:block">
              {detail}
            </span>
          )}
          {time && (
            <span className="shrink-0 text-right font-mono text-caption text-muted-foreground">
              {time}
            </span>
          )}
        </PeekLink>
      ))}
      {shown.length < rows.length && (
        <Link
          href={more.href}
          className={cn(
            "flex h-8 items-center px-3.5 pl-[42px] text-caption text-muted-foreground",
            "transition-colors hover:text-foreground"
          )}
        >
          {more.label(rows.length - shown.length)}
        </Link>
      )}
    </div>
  );
}
