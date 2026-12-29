import { useFormatter, useTranslations } from "next-intl";
import { ArrowUpRight, CalendarDays } from "lucide-react";
import type { Schedule } from "@/api/client";
import { AgentAvatar } from "@/components/AgentAvatar";
import { BoardSectionHeader } from "@/components/board";
import PeekLink from "@/components/TaskPeek/PeekLink";
import { Button } from "@/components/ui/button";
import Link from "@/components/WorkspaceLink";
import { formatDate } from "@/lib/dates";
import { expectedRuns, type ExpectedRun } from "../../tasks/upcoming/upcoming";

const RUNS_SHOWN = 8;

/** What starts next, by day, each trigger once. */
export function NextRuns({ schedule }: { schedule: Schedule }) {
  const t = useTranslations("DashboardPage");
  const format = useFormatter();
  const now = new Date();
  const runs = expectedRuns(schedule.runs, schedule.frequent, now).slice(
    0,
    RUNS_SHOWN
  );
  const today = formatDate(format, now.toISOString());
  const dayLabel = (iso: string) =>
    formatDate(format, iso) === today
      ? t("today")
      : format.dateTime(new Date(iso), {
          weekday: "short",
          day: "numeric",
          month: "short",
        });
  const days = new Map<string, ExpectedRun[]>();
  for (const run of runs) {
    const label = dayLabel(run.firesAt);
    days.set(label, [...(days.get(label) ?? []), run]);
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="border-b border-border px-10 pb-5 pt-7">
        <BoardSectionHeader
          icon={<CalendarDays />}
          color="hsl(var(--foreground))"
          title={t("nextRuns")}
          meta={
            runs.length > 0 && (
              <Button
                asChild
                variant="ghost"
                size="xs"
                className="text-muted-foreground"
              >
                <Link href="/tasks/upcoming">
                  {t("allRuns")}
                  <ArrowUpRight />
                </Link>
              </Button>
            )
          }
        />
      </div>
      {runs.length === 0 ? (
        <Link
          href="/triggers/create"
          className="px-10 py-5 text-compact text-muted-foreground hover:text-foreground"
        >
          {t("nothingScheduled")}
        </Link>
      ) : (
        <div className="flex flex-col gap-4 px-10 py-5 lg:min-h-0 lg:flex-1 lg:overflow-y-auto">
          {[...days].map(([label, dayRuns]) => (
            <div key={label}>
              <div className="mb-1 text-caption font-medium capitalize text-muted-foreground">
                {label}
              </div>
              {dayRuns.map((run) => (
                <PeekLink
                  key={run.id}
                  href={
                    run.taskId
                      ? `/tasks/${run.taskId}`
                      : `/triggers/${run.triggerId}`
                  }
                  className="-mx-2 flex min-w-0 items-center gap-3 rounded-md px-2 py-1.5 text-compact transition-colors hover:bg-muted"
                >
                  <span className="w-10 shrink-0 font-mono text-caption text-muted-foreground">
                    {formatDate(format, run.firesAt, "time")}
                  </span>
                  <span className="min-w-0 flex-1 truncate font-medium text-foreground">
                    {run.title}
                  </span>
                  {run.agentName && (
                    <span className="flex min-w-0 max-w-[40%] shrink-0 items-center gap-1.5 text-caption text-muted-foreground">
                      <AgentAvatar
                        agent={{ id: run.agentId, name: run.agentName }}
                        size="xs"
                      />
                      <span className="truncate">{run.agentName}</span>
                    </span>
                  )}
                </PeekLink>
              ))}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
