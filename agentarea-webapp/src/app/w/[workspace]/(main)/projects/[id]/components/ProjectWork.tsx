"use client";

import { useEffect, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { Bot, Inbox, ListChecks } from "lucide-react";
import { formatRelTime } from "@/app/w/[workspace]/(main)/dashboard/components/relTime";
import { TriggersCard } from "@/app/w/[workspace]/(main)/triggers/components/TriggersCard";
import { AgentAvatar } from "@/components/AgentAvatar";
import {
  EmptyRow,
  GlanceRow,
  SectionCard,
  SectionCardHead,
} from "@/components/Overview/OverviewCard";
import { OverviewTaskRow } from "@/components/Overview/OverviewTaskRow";
import SectionLoadError from "@/components/SectionLoadError";
import { Skeleton } from "@/components/ui/skeleton";
import { useCurrency } from "@/hooks/useCurrency";
import type { TaskResponse } from "@/lib/api";
import { formatMoney } from "@/lib/money";
import { folderWorkAction, type FolderWork } from "@/lib/server-actions";
import { isRunningTask } from "../../../agents/shared/taskStatus";

const RECENT_TASKS = 8;

const newestFirst = (a: TaskResponse, b: TaskResponse) =>
  Date.parse(b.created_at ?? "") - Date.parse(a.created_at ?? "");

/**
 * What the folder's agents do: what waits on a person, who works here, the
 * latest tasks, and the schedules and events that start work.
 */
export default function ProjectWork({
  agents,
}: {
  agents: { id: string; name: string }[];
}) {
  const t = useTranslations("ProjectOverviewPage");
  const tTime = useTranslations("AgentOverviewPage");
  const locale = useLocale();
  const { currency } = useCurrency();
  const [work, setWork] = useState<FolderWork | null>(null);
  const key = agents.map((agent) => agent.id).join(",");

  useEffect(() => {
    let live = true;
    setWork(null);
    folderWorkAction(key ? key.split(",") : []).then((result) => {
      if (live) setWork(result);
    });
    return () => {
      live = false;
    };
  }, [key]);

  if (!key) return null;
  if (!work) return <Skeleton className="h-[320px] w-full" />;

  const names = new Map(agents.map((agent) => [agent.id, agent.name]));
  const ago = (iso?: string | null) => {
    const rel = formatRelTime(iso ?? null, tTime);
    return !iso || rel === tTime("relJustNow")
      ? rel
      : tTime("agoFmt", { time: rel });
  };
  const cost = (task: TaskResponse) =>
    task.total_cost
      ? formatMoney(Number(task.total_cost), currency, locale)
      : "";
  const taskRow = (task: TaskResponse) => (
    <OverviewTaskRow
      key={task.id}
      task={task}
      timeText={ago(task.created_at)}
      costText={cost(task)}
      sub={names.get(task.agent_id)}
    />
  );

  const tasks =
    "items" in work.tasks ? [...work.tasks.items].sort(newestFirst) : [];
  const running = tasks.filter(isRunningTask);
  const recent = [
    ...running,
    ...tasks.filter((task) => !isRunningTask(task)),
  ].slice(0, RECENT_TASKS);

  return (
    <div className="flex flex-col gap-4">
      {"items" in work.waiting && work.waiting.items.length > 0 && (
        <SectionCard>
          <SectionCardHead
            icon={<Inbox />}
            title={t("waiting")}
            count={work.waiting.items.length}
            link={{ label: t("openInbox"), href: "/inbox" }}
          />
          {[...work.waiting.items].sort(newestFirst).map(taskRow)}
        </SectionCard>
      )}

      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
        <SectionCard>
          <SectionCardHead
            icon={<ListChecks />}
            title={t("tasks")}
            link={{ label: t("allTasks"), href: "/tasks" }}
          />
          {"error" in work.tasks ? (
            <SectionLoadError message={work.tasks.error} />
          ) : recent.length ? (
            recent.map(taskRow)
          ) : (
            <EmptyRow text={t("noTasks")} />
          )}
        </SectionCard>

        <div className="flex flex-col gap-4">
          <SectionCard>
            <SectionCardHead
              icon={<Bot />}
              title={t("agents")}
              count={agents.length}
            />
            {agents.map((agent) => {
              const own = tasks.filter((task) => task.agent_id === agent.id);
              const busy = own.filter(isRunningTask).length;
              return (
                <GlanceRow
                  key={agent.id}
                  href={`/agents/${agent.id}`}
                  tile={<AgentAvatar agent={agent} size={28} />}
                  title={agent.name}
                  sub={
                    busy > 0
                      ? t("agentBusy", { count: busy })
                      : own[0]
                        ? t("agentLastTask", { time: ago(own[0].created_at) })
                        : t("agentIdle")
                  }
                />
              );
            })}
          </SectionCard>

          <TriggersCard section={work.triggers} names={names} />
        </div>
      </div>
    </div>
  );
}
