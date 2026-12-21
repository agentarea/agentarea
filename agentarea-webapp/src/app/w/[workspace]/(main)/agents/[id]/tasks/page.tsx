import { Suspense } from "react";
import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";
import { taskColumnLayout } from "@/app/w/[workspace]/(main)/tasks/components/taskColumns";
import { TasksData } from "@/app/w/[workspace]/(main)/tasks/components/TasksData";
import TasksSkeleton from "@/app/w/[workspace]/(main)/tasks/components/TasksSkeleton";
import TasksStatusFilter from "@/app/w/[workspace]/(main)/tasks/components/TasksStatusFilter";
import SavedTasksContent from "@/app/w/[workspace]/(main)/tasks/saved/components/SavedTasksContent";
import { ContentSubheader } from "@/components/ContentBlock/ContentBlock";
import EmptyState from "@/components/EmptyState";
import TasksScene from "@/components/illustrations/TasksScene";
import SearchInput from "@/components/SearchInput";
import SubheaderToolbar from "@/components/SubheaderToolbar";
import { getAgent, type Agent } from "@/lib/api";
import { statusesForFilter } from "@/lib/taskStatusFilter";
import AgentTasksSections, { SAVED_SECTION } from "./AgentTasksSections";

export const metadata: Metadata = {
  title: "Agent Tasks",
};

interface Props {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}

/**
 * The agent's tasks, built from the same parts as /tasks — subheader, loader,
 * table — narrowed to this agent and without its agent column.
 */
export default async function AgentTasksPage({ params, searchParams }: Props) {
  const [{ id }, query, t] = await Promise.all([
    params,
    searchParams,
    getTranslations("TasksPage"),
  ]);

  const agentRes = await getAgent(id);
  const agent = agentRes.data as Agent | undefined;
  if (!agent) notFound();

  const saved = query.section === SAVED_SECTION;
  const search = typeof query.search === "string" ? query.search : "";
  const rawStatus = query.status;
  const statuses =
    rawStatus === undefined
      ? []
      : typeof rawStatus === "string"
        ? statusesForFilter(rawStatus)
        : null;
  if (statuses === null) notFound();

  // Only an unfiltered list that comes back empty means the agent never ran;
  // a search or a status with no match keeps the shared "no matches" state.
  const neverRan =
    !search && statuses.length === 0 ? (
      <EmptyState
        title={t("noTasks")}
        description={t("noTasksDescription")}
        visual={<TasksScene />}
        visualSize="md"
        hints={[
          { text: t("agentNoTasksHintTrigger"), href: "/triggers" },
          { text: t("noTasksHintElsewhere") },
        ]}
        action={{
          label: t("agentStartTaskAction"),
          href: `/agents/${agent.slug || agent.id}/new-task`,
        }}
      />
    ) : undefined;

  return (
    <div className="flex h-full flex-col overflow-hidden">
      <ContentSubheader>
        <SubheaderToolbar
          categories={<AgentTasksSections />}
          search={<SearchInput urlParamName="search" />}
          controls={saved ? undefined : <TasksStatusFilter />}
        />
      </ContentSubheader>
      <div className="h-full overflow-auto px-4 py-5">
        {saved ? (
          <Suspense key={`saved-${search}`} fallback={null}>
            <SavedTasksContent query={search} agentId={agent.id} />
          </Suspense>
        ) : (
          <Suspense
            key={`${search}-${statuses.join(",")}`}
            fallback={
              <TasksSkeleton
                viewMode="table"
                columns={taskColumnLayout(t, { showAgent: false })}
              />
            }
          >
            <TasksData
              query={{ search, creator: "", statuses, agentId: agent.id }}
              viewMode="table"
              showAgent={false}
              empty={neverRan}
            />
          </Suspense>
        )}
      </div>
    </div>
  );
}
