import { Skeleton } from "@/components/ui/skeleton";
import FeedSkeleton from "../components/feed/FeedSkeleton";

// The page's content while it loads: the sources beside the events. The
// header and the tabs stay (layout).
export default function Loading() {
  return (
    <div
      className="flex min-w-0 flex-1 flex-col md:flex-row"
      aria-hidden="true"
    >
      <div className="flex shrink-0 flex-col gap-1 border-b border-border px-2 py-4 md:w-[300px] md:border-b-0 md:border-r">
        <Skeleton className="mx-2 mb-2 h-3 w-16" />
        {[0, 1, 2].map((i) => (
          <div key={i} className="flex items-center gap-2.5 px-2 py-2">
            <Skeleton className="h-7 w-7 rounded-md" />
            <Skeleton className="h-3.5 w-36" />
          </div>
        ))}
      </div>
      <div className="min-w-0 flex-1 px-4 py-5">
        <FeedSkeleton />
      </div>
    </div>
  );
}
