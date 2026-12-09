import { getLocale, getTranslations } from "next-intl/server";
import type {
  TaskWithAgent,
  ToolCallApprovalResponse,
} from "@/api/client/types.gen";
import { RowGroup, type Row } from "@/components/DashboardRow";
import EmptyState from "@/components/EmptyState";
import RetryEmptyState from "@/components/EmptyState/RetryEmptyState";
import { TaskStatus } from "@/components/TaskStatus";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { WorkspaceIcon } from "@/components/WorkspaceIcon";
import { getMyInbox, getMyTasks } from "@/lib/api";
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

/** What waits on the caller in every workspace, a group per workspace. */
export async function AllInboxList() {
  const [t, tToolCalls, locale, res, workspaces] = await Promise.all([
    getTranslations("AllWorkspacesPage"),
    getTranslations("InboxPage.toolCalls"),
    getLocale(),
    getMyInbox(),
    getWorkspaces(),
  ]);
  if (res.error || !res.data) {
    console.error("Failed to load the inbox of every workspace", res.error);
    return (
      <RetryEmptyState
        title={t("loadFailed")}
        description={apiErrorMessage(res, t("loadFailed"))}
      />
    );
  }
  const now = new Date();
  const ago = (iso: string) => relativeTime(iso, now, locale);

  const groups = new Map<
    string,
    { workspace: WorkspaceRef; rows: { at: number; row: Row }[] }
  >();
  const add = (workspace: WorkspaceRef, at: string, row: Row) => {
    const group = groups.get(workspace.slug) ?? { workspace, rows: [] };
    group.rows.push({ at: Date.parse(at), row });
    groups.set(workspace.slug, group);
  };

  for (const { workspace_id, workspace_slug, task } of res.data.tasks) {
    const workspace = workspaceOf(workspaces, workspace_id, workspace_slug);
    add(
      workspace,
      task.created_at,
      taskRow(
        workspace,
        task,
        firstLine(task.description) || t("untitledTask"),
        task.escalation_tool_name
          ? t("wantsTool", { tool: task.escalation_tool_name })
          : null,
        ago(task.created_at)
      )
    );
  }
  for (const { workspace_id, workspace_slug, approval } of res.data
    .tool_calls) {
    const workspace = workspaceOf(workspaces, workspace_id, workspace_slug);
    add(workspace, approval.created_at, {
      key: `${workspace.slug}/approval/${approval.id}`,
      href: workspacePath(workspace.slug, `/approve/${approval.id}`),
      status: (
        <StatusIndicator
          kind="attention"
          size="sm"
          aria-label={tToolCalls("waiting")}
        />
      ),
      title: tToolCalls("row", {
        tool: approval.tool,
        connector: approval.connector,
      }),
      detail: toolCallVia(approval, tToolCalls),
      time: ago(approval.created_at),
    });
  }

  if (groups.size === 0) {
    return (
      <EmptyState
        title={t("inboxEmpty")}
        description={t("inboxEmptyDescription")}
        iconsType="healthy"
      />
    );
  }

  return (
    <div>
      {[...groups.values()].map(({ workspace, rows }) => (
        <RowGroup
          key={workspace.slug}
          label={workspace.name}
          icon={<WorkspaceIcon workspace={workspace} size={16} />}
          rows={rows.sort((a, b) => b.at - a.at).map(({ row }) => row)}
        />
      ))}
    </div>
  );
}

function toolCallVia(
  approval: ToolCallApprovalResponse,
  t: (key: string, values?: Record<string, string>) => string
): string {
  return approval.client_name
    ? t("via", { client: approval.client_name })
    : t("viaMcp");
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

/** One workspace at a glance: what waits on the caller, what runs, what ended. */
export async function WorkspaceSummary({ slug }: { slug: string }) {
  const [t, tToolCalls, locale, inbox, tasks, workspaces] = await Promise.all([
    getTranslations("AllWorkspacesPage"),
    getTranslations("InboxPage.toolCalls"),
    getLocale(),
    getMyInbox({ workspace: slug }),
    getMyTasks({ workspace: slug, top_level: true, limit: TASKS_SHOWN }),
    getWorkspaces(),
  ]);
  if (inbox.error || !inbox.data || tasks.error || !tasks.data) {
    const failed = inbox.error || !inbox.data ? inbox : tasks;
    console.error(
      "Failed to load the summary of a workspace",
      slug,
      failed.error
    );
    return (
      <RetryEmptyState
        title={t("loadFailed")}
        description={apiErrorMessage(failed, t("loadFailed"))}
      />
    );
  }
  const now = new Date();
  const ago = (iso: string) => relativeTime(iso, now, locale);

  const waiting: { at: number; row: Row }[] = [];
  for (const { workspace_id, workspace_slug, task } of inbox.data.tasks) {
    const workspace = workspaceOf(workspaces, workspace_id, workspace_slug);
    waiting.push({
      at: Date.parse(task.created_at),
      row: taskRow(
        workspace,
        task,
        firstLine(task.description) || t("untitledTask"),
        task.escalation_tool_name
          ? t("wantsTool", { tool: task.escalation_tool_name })
          : null,
        ago(task.created_at)
      ),
    });
  }
  for (const { workspace_slug, approval } of inbox.data.tool_calls) {
    waiting.push({
      at: Date.parse(approval.created_at),
      row: {
        key: `${workspace_slug}/approval/${approval.id}`,
        href: workspacePath(workspace_slug, `/approve/${approval.id}`),
        status: (
          <StatusIndicator
            kind="attention"
            size="sm"
            aria-label={tToolCalls("waiting")}
          />
        ),
        title: tToolCalls("row", {
          tool: approval.tool,
          connector: approval.connector,
        }),
        detail: toolCallVia(approval, tToolCalls),
        time: ago(approval.created_at),
      },
    });
  }

  const running: Row[] = [];
  const finished: Row[] = [];
  for (const { workspace_id, workspace_slug, task } of tasks.data) {
    const group = taskStatusGroup(task.status);
    // What waits on a person is already listed above, from the inbox.
    if (group === "attention") continue;
    const workspace = workspaceOf(workspaces, workspace_id, workspace_slug);
    (group === "active" ? running : finished).push(
      taskRow(
        workspace,
        task,
        firstLine(task.description) || t("untitledTask"),
        null,
        ago(task.created_at)
      )
    );
  }

  if (waiting.length + running.length + finished.length === 0) {
    return (
      <EmptyState
        title={t("tasksEmpty")}
        description={t("workspaceEmptyDescription")}
        iconsType="tasks"
      />
    );
  }

  return (
    <div>
      <RowGroup
        label={t("needsYou")}
        kind="attention"
        rows={waiting.sort((a, b) => b.at - a.at).map(({ row }) => row)}
      />
      <RowGroup label={t("running")} kind="running" rows={running} />
      <RowGroup label={t("finished")} kind="done" rows={finished} />
    </div>
  );
}
