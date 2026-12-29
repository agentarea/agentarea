import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { ArrowUpRight } from "lucide-react";
import type { Blockers, DashboardTask } from "@/api/client";
import { AgentAvatar } from "@/components/AgentAvatar";
import { BoardSectionHeader } from "@/components/board";
import EmptyState from "@/components/EmptyState";
import TasksScene from "@/components/illustrations/TasksScene";
import PeekLink from "@/components/TaskPeek/PeekLink";
import { TaskStatus } from "@/components/TaskStatus";
import { Button } from "@/components/ui/button";
import { CollapsibleGroup } from "@/components/ui/group-header";
import { InteractiveListRow } from "@/components/ui/interactive-list-row";
import { StatusIndicator } from "@/components/ui/status-indicator";
import Link from "@/components/WorkspaceLink";
import { EntityIcon } from "@/lib/entity-icons";
import type { StatusKind } from "@/lib/status";
import { formatRelTime } from "./relTime";
import { agentsWork, type AgentWork } from "./summary";

/** An agent and its latest task, in the columns of a DashboardRow. */
function AgentRow({ work }: { work: AgentWork }) {
  const t = useTranslations("DashboardPage");
  return (
    <PeekLink href={`/tasks/${work.taskId}`} className="block">
      <InteractiveListRow
        className="px-10 py-3"
        start={
          <AgentAvatar
            agent={{ id: work.agentId, name: work.agentName ?? "" }}
            size="xs"
          />
        }
      >
        <div className="flex w-full min-w-0 items-center gap-3 text-caption text-muted-foreground">
          <span className="min-w-0 flex-1 md:contents">
            <span className="block truncate text-control font-medium text-foreground md:w-[30%] md:shrink-0">
              {work.agentName ?? t("deletedAgent")}
            </span>
            <span className="block min-w-0 truncate md:flex-1">
              {work.title || t("untitledTask")}
            </span>
          </span>
          <TaskStatus status={work.status} className="shrink-0" />
          <span className="shrink-0 truncate text-right font-mono md:w-[56px]">
            {formatRelTime(work.at, t)}
          </span>
        </div>
      </InteractiveListRow>
    </PeekLink>
  );
}

function AgentGroup({
  label,
  kind,
  agents,
}: {
  label: string;
  kind: StatusKind;
  agents: AgentWork[];
}): ReactNode {
  if (agents.length === 0) return null;
  return (
    <CollapsibleGroup
      label={label}
      count={agents.length}
      icon={<StatusIndicator kind={kind} size="sm" aria-label={label} />}
      sticky={false}
      headerClassName="px-10 lg:sticky lg:top-0 lg:z-10"
    >
      {agents.map((work) => (
        <AgentRow key={work.agentId} work={work} />
      ))}
    </CollapsibleGroup>
  );
}

/** Who did what: each agent by the task it is on, or the last it did. */
export function AgentsPanel({
  active,
  recent,
  blockers,
}: {
  active: DashboardTask[];
  recent: DashboardTask[];
  blockers: Blockers;
}) {
  const t = useTranslations("DashboardPage");
  const agents = agentsWork(active, recent, blockers);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="border-b border-border px-10 pb-5 pt-7">
        <BoardSectionHeader
          icon={<EntityIcon kind="agent" />}
          color="hsl(var(--foreground))"
          title={t("agentsWork")}
          meta={
            <Button
              asChild
              variant="ghost"
              size="xs"
              className="text-muted-foreground"
            >
              <Link href="/tasks">
                {t("allTasks")}
                <ArrowUpRight />
              </Link>
            </Button>
          }
        />
      </div>
      {agents.length === 0 ? (
        <EmptyState
          // A panel, not a page: the scene shrinks to fit.
          visual={<TasksScene />}
          visualSize="sm"
          title={t("noTasks")}
          description={t("noTasksHint")}
          // Tasks start from an agent, same as the empty Tasks page.
          action={{ label: t("noTasksAction"), href: "/agents" }}
          className="border-0 bg-transparent p-6 shadow-none hover:bg-transparent dark:bg-transparent dark:hover:bg-transparent"
        />
      ) : (
        <div className="lg:min-h-0 lg:flex-1 lg:overflow-y-auto">
          <AgentGroup
            label={t("runningNow")}
            kind="running"
            agents={agents.filter((a) => a.running)}
          />
          <AgentGroup
            label={t("lastDone")}
            kind="done"
            agents={agents.filter((a) => !a.running)}
          />
        </div>
      )}
    </div>
  );
}
