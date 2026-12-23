import { getTranslations } from "next-intl/server";
import type {
  TaskDefinitionResponse,
  TriggerResponse,
} from "@/api/client/types.gen";
import {
  describeTriggerSchedule,
  getTriggerHealth,
} from "@/app/w/[workspace]/(main)/triggers/components/triggerDisplay";
import { AgentAvatar } from "@/components/AgentAvatar";
import EmptyState from "@/components/EmptyState";
import GridAndTableViews from "@/components/GridAndTableViews/GridAndTableViews";
import SavedTasksScene from "@/components/illustrations/SavedTasksScene";
import SectionLoadError from "@/components/SectionLoadError";
import Link from "@/components/WorkspaceLink";
import { listAgents, listTaskDefinitions, listTriggers } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { unwrapSoftBreaks } from "@/lib/events/toolText";
import { RunSavedTaskButton } from "./RunSavedTaskButton";

// The API's ceiling: a page past it would show its tasks as manual.
const ALL = 1000;

/**
 * Saved tasks, narrowed by `query` to those whose name, text or agent has it,
 * or to one agent's. Each says when it runs: the triggers that start it.
 */
export default async function SavedTasksContent({
  query,
  agentId,
}: {
  query: string;
  /** One agent's saved tasks, without the agent column; none renders nothing. */
  agentId?: string;
}) {
  const t = await getTranslations("TasksPage");
  const tTriggers = await getTranslations("TriggersCard");
  const [definitionsRes, agentsRes, triggersRes] = await Promise.all([
    listTaskDefinitions({ agent_id: agentId, limit: ALL }),
    agentId ? Promise.resolve({ data: [], error: undefined }) : listAgents(),
    listTriggers({ agent_id: agentId, limit: ALL }),
  ]);
  const failed = [definitionsRes, agentsRes, triggersRes].find(
    (res) => res.error
  );
  if (failed) {
    return (
      <SectionLoadError
        message={apiErrorMessage(failed, t("savedLoadFailed"))}
      />
    );
  }
  const definitions = definitionsRes.data ?? [];
  const agents = agentsRes.data ?? [];
  const startedBy = new Map<string, TriggerResponse[]>();
  for (const trigger of (triggersRes.data ?? []) as TriggerResponse[]) {
    if (!trigger.task_definition_id) continue;
    startedBy.set(trigger.task_definition_id, [
      ...(startedBy.get(trigger.task_definition_id) ?? []),
      trigger,
    ]);
  }
  const agentName = new Map(agents.map((a) => [a.id, a.name]));
  const needle = query.trim().toLocaleLowerCase();
  const shown = needle
    ? definitions.filter((d) =>
        [d.name, d.description, agentName.get(d.agent_id) ?? ""].some((text) =>
          text.toLocaleLowerCase().includes(needle)
        )
      )
    : definitions;
  if (agentId && shown.length === 0) return null;

  const columns = [
    {
      header: t("savedName"),
      accessor: "name",
      rowLink: true,
      render: (name: string, d: TaskDefinitionResponse) => (
        <div className="min-w-0">
          <div className="font-medium">{name}</div>
          <div className="mt-1 max-w-xl text-caption text-muted-foreground line-clamp-2">
            {d.description}
          </div>
        </div>
      ),
    },
    {
      header: t("savedWhen"),
      accessor: "id",
      render: (id: string) => {
        const triggers = startedBy.get(id) ?? [];
        if (!triggers.length) {
          return (
            <span className="text-caption text-muted-foreground">
              {t("savedManual")}
            </span>
          );
        }
        return (
          <div className="flex flex-col gap-0.5 text-caption">
            {triggers.map((trigger) => {
              const on = getTriggerHealth(trigger) === "active";
              return (
                <Link
                  key={trigger.id}
                  href={`/triggers/${trigger.id}`}
                  className="truncate hover:underline"
                >
                  <span
                    className={on ? "text-foreground" : "text-muted-foreground"}
                  >
                    {trigger.trigger_type === "cron"
                      ? describeTriggerSchedule(trigger)
                      : tTriggers("event")}
                  </span>
                  <span className="text-muted-foreground">
                    {" · "}
                    {on ? tTriggers("on") : tTriggers("off")}
                  </span>
                </Link>
              );
            })}
          </div>
        );
      },
    },
    ...(agentId
      ? []
      : [
          {
            header: t("agent"),
            accessor: "agent_id",
            render: (agentId: string) => {
              const name = agentName.get(agentId);
              return name ? (
                <div className="flex items-center gap-2 text-body">
                  <AgentAvatar agent={{ id: agentId, name }} size="xs" />
                  <span className="truncate">{name}</span>
                </div>
              ) : (
                <span className="text-caption text-muted-foreground">—</span>
              );
            },
          },
        ]),
    {
      header: "",
      accessor: "id",
      render: (id: string) => <RunSavedTaskButton definitionId={id} />,
    },
  ];

  const table = (
    <GridAndTableViews
      viewMode="table"
      data={shown}
      columns={columns}
      // The composer carries only the text: a task with steps or a check runs from its button.
      rowHref={(d: TaskDefinitionResponse) =>
        d.steps?.length || d.acceptance
          ? ""
          : `/workplace?${new URLSearchParams({ agent: d.agent_id, prompt: unwrapSoftBreaks(d.description) })}`
      }
      cardContent={(d: TaskDefinitionResponse) => (
        <div className="font-medium">{d.name}</div>
      )}
      emptyState={
        needle ? (
          <EmptyState
            title={t("noMatchingTasks")}
            description={t("noMatchingTasksDescription", {
              query: query.trim(),
            })}
            variant="noMatches"
          />
        ) : (
          <EmptyState
            title={t("savedEmptyTitle")}
            description={t("savedEmptyDescription")}
            visual={<SavedTasksScene />}
          />
        )
      }
    />
  );
  return agentId ? (
    <section className="mb-6">
      <h2 className="mb-2 text-compact font-semibold">{t("agentSavedTitle")}</h2>
      {table}
    </section>
  ) : (
    table
  );
}
