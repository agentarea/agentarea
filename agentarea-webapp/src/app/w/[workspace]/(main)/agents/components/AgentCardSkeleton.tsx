import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

/**
 * Loading placeholder for `AgentCard`. Mirrors its exact structure — avatar +
 * title row, two description lines, the model and run row, and the bordered footer with tool chips — so the grid
 * doesn't shift when real data replaces the skeleton.
 */
export default function AgentCardSkeleton() {
  return (
    <Card
      className={cn(
        "relative flex h-full flex-col justify-between overflow-hidden p-0",
        "border border-zinc-200 dark:border-zinc-800",
        "bg-white dark:bg-zinc-900"
      )}
      aria-hidden="true"
    >
      <div className="relative z-10 flex h-full flex-col justify-between">
        <div className="flex flex-col gap-2.5 px-[16px] py-[16px] md:px-[20px] lg:px-[24px]">
          <div className="flex items-center gap-2">
            {/* avatar — AgentAvatar size="sm" is h-6 w-6 rounded-md */}
            <Skeleton className="h-6 w-6 shrink-0 rounded-md" />
            <Skeleton className="h-4 w-32" />
          </div>
          {/* description — two lines, as the card always reserves */}
          <div className="flex min-h-[2lh] flex-col justify-center gap-1.5 text-[13px] leading-snug">
            <Skeleton className="h-3 w-full" />
            <Skeleton className="h-3 w-2/3" />
          </div>
          {/* model · last run · where tasks come from */}
          <div className="flex items-center gap-4 text-sm">
            <Skeleton className="h-5 w-24 rounded-full" />
            <Skeleton className="h-4 w-16" />
            <Skeleton className="h-4 w-10" />
          </div>
        </div>

        <div
          className={cn(
            "relative overflow-hidden border-t",
            "border-zinc-200/60 dark:border-zinc-700/60",
            "pl-[16px] pr-[8px] py-[10px] md:pl-[20px] md:pr-[10px] lg:pl-[24px] lg:pr-[10px]"
          )}
        >
          <div className="relative z-10 flex items-center justify-between">
            {/* tool chips — overlapping h-6 w-6 circles */}
            <div className="flex -space-x-1.5">
              <Skeleton className="h-6 w-6 rounded-full" />
              <Skeleton className="h-6 w-6 rounded-full" />
              <Skeleton className="h-6 w-6 rounded-full" />
            </div>
            <Skeleton className="h-4 w-4 rounded-sm" />
          </div>
        </div>
      </div>
    </Card>
  );
}
