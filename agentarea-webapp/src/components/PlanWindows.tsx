import { useFormatter, useTranslations } from "next-intl";
import type { PlanUsageWindow } from "@/api/client/types.gen";
import { CapMeter, capTone } from "@/components/CapMeter";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

const WEEK = 7 * 24 * 60;

export function PlanWindowsSkeleton() {
  return (
    <div className="space-y-3">
      <Skeleton className="h-6 w-full" />
      <Skeleton className="h-6 w-full" />
    </div>
  );
}

/** What is left of a subscription in each of its usage windows as of `now`, the request's time. */
export function PlanWindows({
  windows,
  now,
}: {
  windows: PlanUsageWindow[];
  now: Date;
}) {
  const t = useTranslations("PlanUsage");
  const format = useFormatter();

  const length = ({ window_minutes: minutes }: PlanUsageWindow) => {
    if (!minutes) return t("window");
    if (minutes === WEEK) return t("week");
    return minutes < 24 * 60
      ? t("hours", { count: Math.round(minutes / 60) })
      : t("days", { count: Math.round(minutes / 60 / 24) });
  };

  return (
    <div className="space-y-3">
      {windows.map((window) => {
        const spent = Math.round(window.used_percent);
        const resets = window.resets_at
          ? new Date(window.resets_at * 1000)
          : null;
        const when = resets ? format.relativeTime(resets, now) : null;
        // A reading from before the reset says nothing of the window since.
        const over = resets !== null && resets <= now;
        return (
          <div key={window.window_minutes ?? "window"} className="text-caption">
            <div className="flex items-baseline justify-between gap-2">
              <span className="text-muted-foreground">{length(window)}</span>
              {over ? (
                <span className="text-muted-foreground">
                  {t("startedOver", { when: when ?? "" })}
                </span>
              ) : (
                <span className={cn("font-medium", capTone(spent))}>
                  {t("left", { percent: Math.max(0, 100 - spent) })}
                </span>
              )}
            </div>
            {!over && <CapMeter pct={spent} className="mt-1" />}
            {!over && when ? (
              <p className="mt-1 text-muted-foreground">
                {t("resets", { when })}
              </p>
            ) : null}
          </div>
        );
      })}
    </div>
  );
}
