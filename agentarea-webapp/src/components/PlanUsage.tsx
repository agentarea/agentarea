import { Suspense } from "react";
import { getNow, getTranslations } from "next-intl/server";
import { PlanWindows } from "@/components/PlanWindows";
import { Skeleton } from "@/components/ui/skeleton";
import { getPlanUsage } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";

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
  const [t, now, result] = await Promise.all([
    getTranslations("PlanUsage"),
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

  return <PlanWindows windows={result.data.windows} now={now} />;
}
