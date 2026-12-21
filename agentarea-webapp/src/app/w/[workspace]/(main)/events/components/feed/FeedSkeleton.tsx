import { InfoPanelBody } from "@/components/InfoPanel";
import { Skeleton } from "@/components/ui/skeleton";
import { DAY_CARD, DayDivider } from "./FeedDay";

export function FeedRowsSkeleton({ rows = 12 }: { rows?: number }) {
  return (
    // The day between its rules, then its rows: FeedRow's time, glyph, what,
    // where and result.
    <div className="min-w-0 space-y-2" aria-hidden="true">
      <DayDivider>
        <Skeleton className="h-3 w-16" />
      </DayDivider>
      <div className={DAY_CARD}>
        {Array.from({ length: rows }, (_, i) => (
          <div key={i}>
            <div className="flex items-center gap-3 border-b border-zinc-200 px-4 py-1.5 dark:border-zinc-700">
              <Skeleton className="h-3 w-10" />
              <span className="ml-6 flex min-w-0 flex-1 items-center gap-3">
                <Skeleton className="h-5 w-5 shrink-0 rounded-sm" />
                <Skeleton
                  className={`h-3 ${i % 3 === 0 ? "w-56" : i % 3 === 1 ? "w-40" : "w-48"}`}
                />
              </span>
              <span className="hidden w-48 shrink-0 md:block">
                <Skeleton className="h-3 w-24" />
              </span>
              <span className="hidden w-44 shrink-0 justify-end md:flex">
                <Skeleton className="h-3 w-16" />
              </span>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

export default function FeedSkeleton() {
  return <FeedRowsSkeleton />;
}

/** The side panel while the open event loads: its header, envelope, handlers and body. */
export function FeedEventPanelSkeleton() {
  return (
    <div aria-hidden="true">
      <div className="space-y-2 px-3 py-3">
        <Skeleton className="h-3 w-40" />
        <Skeleton className="h-4 w-56" />
      </div>
      <InfoPanelBody>
        <Skeleton className="h-3 w-20" />
        <div className="grid grid-cols-[4.5rem_minmax(0,1fr)] gap-x-3 gap-y-2.5">
          {["w-24", "w-32", "w-44", "w-40", "w-28"].map((width, i) => (
            <div key={i} className="contents">
              <Skeleton className="h-3.5 w-14" />
              <Skeleton className={`h-3.5 ${width}`} />
            </div>
          ))}
        </div>
        <div className="space-y-2">
          <Skeleton className="h-3 w-20" />
          <Skeleton className="h-16 w-full rounded-md" />
        </div>
        <div className="space-y-2">
          <Skeleton className="h-3 w-16" />
          <Skeleton className="h-40 w-full rounded-md" />
        </div>
      </InfoPanelBody>
    </div>
  );
}
