import { Suspense } from "react";
import { getFormatter, getNow, getTranslations } from "next-intl/server";
import type { PlanUsageWindow } from "@/api/client/types.gen";
import { CapMeter, capTone } from "@/components/CapMeter";
import { Skeleton } from "@/components/ui/skeleton";
import { getPlanUsage } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { cn } from "@/lib/utils";

const WEEK = 7 * 24 * 60;

/** What is left of a ChatGPT plan's usage windows, asked of ChatGPT as the page renders. */
export default function PlanUsage({ configId }: { configId: string }) {
  return (
    <Suspense
      fallback={
        <div className="space-y-3">
          <Skeleton className="h-6 w-full" />
          <Skeleton className="h-6 w-full" />
        </div>
      }
    >
      <PlanUsageWindows configId={configId} />
    </Suspense>
  );
}

async function PlanUsageWindows({ configId }: { configId: string }) {
  const [t, format, now, result] = await Promise.all([
    getTranslations("PlanUsage"),
    getFormatter(),
    getNow(),
    getPlanUsage(configId),
  ]);
  if (!result.data) {
    console.error(
      "Failed to load plan usage:",
      apiErrorMessage(result, configId)
    );
    return (
      <p className="text-caption text-muted-foreground">
        {result.status === 409 ? t("signInExpired") : t("unavailable")}
      </p>
    );
  }

  const length = ({ window_minutes: minutes }: PlanUsageWindow) => {
    if (!minutes) return t("window");
    if (minutes === WEEK) return t("week");
    return minutes < 24 * 60
      ? t("hours", { count: Math.round(minutes / 60) })
      : t("days", { count: Math.round(minutes / 60 / 24) });
  };

  return (
    <div className="space-y-3">
      {result.data.windows.map((window) => {
        const spent = Math.round(window.used_percent);
        return (
          <div key={window.window_minutes ?? "window"} className="text-caption">
            <div className="flex items-baseline justify-between gap-2">
              <span className="text-muted-foreground">{length(window)}</span>
              <span className={cn("font-medium", capTone(spent))}>
                {t("left", { percent: Math.max(0, 100 - spent) })}
              </span>
            </div>
            <CapMeter pct={spent} className="mt-1" />
            {window.resets_at ? (
              <p className="mt-1 text-muted-foreground">
                {t("resets", {
                  when: format.relativeTime(
                    new Date(window.resets_at * 1000),
                    now
                  ),
                })}
              </p>
            ) : null}
          </div>
        );
      })}
    </div>
  );
}
