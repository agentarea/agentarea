import { getTranslations } from "next-intl/server";
import { InboxClient } from "@/components/Inbox/InboxClient";
import type {
  InboxTask,
  InboxToolCall,
  InboxWorkspace,
} from "@/components/Inbox/inboxShared";
import { getMyInbox } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { getWorkspaces } from "@/lib/workspace-context";

/** The workspace inbox, with what waits on the caller in every workspace. */
export async function AllInboxData() {
  const [t, tInbox, res, workspaces] = await Promise.all([
    getTranslations("AllWorkspacesPage"),
    getTranslations("InboxPage"),
    getMyInbox(),
    getWorkspaces(),
  ]);
  // A workspace the list no longer has keeps its slug as its name.
  const workspaceOf = (slug: string): InboxWorkspace => ({
    slug,
    name: workspaces.find((w) => w.slug === slug)?.name ?? slug,
  });

  let items: InboxTask[] = [];
  let toolCalls: InboxToolCall[] = [];
  let error: string | null = null;
  if (res.error || !res.data) {
    console.error("Failed to load the inbox of every workspace", res.error);
    error = apiErrorMessage(res, tInbox("loadFailed"));
  } else {
    items = res.data.tasks.map(({ workspace_slug, task }) => ({
      ...task,
      workspace: workspaceOf(workspace_slug),
    }));
    toolCalls = res.data.tool_calls.map(({ workspace_slug, approval }) => ({
      ...approval,
      workspace: workspaceOf(workspace_slug),
    }));
  }

  return (
    <InboxClient
      items={items}
      error={error}
      decisions={[]}
      decisionsTotal={0}
      decisionsError={null}
      toolCalls={toolCalls}
      toolCallsError={null}
      breadcrumb={[{ label: t("title") }, { label: t("inbox") }]}
      allWorkspaces
    />
  );
}
