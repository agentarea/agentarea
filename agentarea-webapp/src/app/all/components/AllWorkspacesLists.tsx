import { getLocale, getTranslations } from "next-intl/server";
import type { TaskWithAgent } from "@/api/client/types.gen";
import { RowGroup, type Row } from "@/components/DashboardRow";
import EmptyState from "@/components/EmptyState";
import RetryEmptyState from "@/components/EmptyState/RetryEmptyState";
import { TaskStatus } from "@/components/TaskStatus";
import { getMyTasks } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { relativeTime } from "@/lib/relativeTime";
import { taskStatusGroup } from "@/lib/taskStatusFilter";
import { getWorkspaces } from "@/lib/workspace-context";
import { workspacePath } from "@/lib/workspace-routes";
import type { Workspace } from "@/lib/workspaces";

type WorkspaceRef = Pick<Workspace, "id" | "slug" | "name" | "logo_url">;

const TASKS_SHOWN = 200;

/** The workspace a row names; one the list no longer has keeps its slug as its name. */
function workspaceOf(
  workspaces: Workspace[],
  id: string,
  slug: string
): WorkspaceRef {
  return (
    workspaces.find((workspace) => workspace.slug === slug) ?? {
      id,
      slug,
      name: slug,
      logo_url: null,
    }
  );
}

function firstLine(text: string | null | undefined): string {
  return (text ?? "").split("\n", 1)[0].trim();
}

function taskRow(
  workspace: WorkspaceRef,
  task: TaskWithAgent,
  title: string,
  detail: string | null,
  time: string | null
): Row {
  return {
    key: `${workspace.slug}/${task.id}`,
    href: workspacePath(workspace.slug, `/tasks/${task.id}`),
    status: <TaskStatus status={task.status} size="sm" caption="never" />,
    title,
    detail,
    agent: task.agent_name
      ? { id: task.agent_id, name: task.agent_name }
      : null,
    time,
  };
}


/** The newest tasks of every workspace: what waits on a person, what runs, what ended. */
export async function AllTasksList() {
  const [t, locale, res, workspaces] = await Promise.all([
    getTranslations("AllWorkspacesPage"),
    getLocale(),
    getMyTasks({ top_level: true, limit: TASKS_SHOWN }),
    getWorkspaces(),
  ]);
  if (res.error || !res.data) {
    console.error("Failed to load the tasks of every workspace", res.error);
    return (
      <RetryEmptyState
        title={t("loadFailed")}
        description={apiErrorMessage(res, t("loadFailed"))}
      />
    );
  }
  if (res.data.length === 0) {
    return (
      <EmptyState
        title={t("tasksEmpty")}
        description={t("tasksEmptyDescription")}
        iconsType="tasks"
      />
    );
  }
  const now = new Date();
  const byGroup = {
    attention: [] as Row[],
    active: [] as Row[],
    finished: [] as Row[],
  };
  for (const { workspace_id, workspace_slug, task } of res.data) {
    const workspace = workspaceOf(workspaces, workspace_id, workspace_slug);
    byGroup[taskStatusGroup(task.status)].push(
      taskRow(
        workspace,
        task,
        firstLine(task.description) || t("untitledTask"),
        workspace.name,
        relativeTime(task.created_at, now, locale)
      )
    );
  }

  return (
    <div>
      <RowGroup
        label={t("needsYou")}
        kind="attention"
        rows={byGroup.attention}
      />
      <RowGroup label={t("running")} kind="running" rows={byGroup.active} />
      <RowGroup label={t("finished")} kind="done" rows={byGroup.finished} />
    </div>
  );
}
