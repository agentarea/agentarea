import { getTranslations } from "next-intl/server";
import EmptyState from "@/components/EmptyState";
import TasksScene from "@/components/illustrations/TasksScene";
import { readUiPrefs } from "@/lib/ui-prefs-server";
import { TasksData } from "../../../tasks/components/TasksData";
import { getMemberCached } from "../memberDetail";

interface Props {
  params: Promise<{ userId: string }>;
}

/** Every task this member started, drawn by the workspace task list. */
export default async function MemberTasksPage({ params }: Props) {
  const { userId } = await params;
  const [{ member, currentUser, label }, uiPrefs, t, tTasks] =
    await Promise.all([
      getMemberCached(userId),
      readUiPrefs(),
      getTranslations("MembersPage.detail"),
      getTranslations("TasksPage"),
    ]);
  const isSelf = member.user_id === currentUser.id;

  return (
    <div className="h-full overflow-y-auto px-4 py-5">
      <TasksData
        query={{ statuses: [], search: "", creator: member.user_id }}
        viewMode={uiPrefs.views["tab_tasks"] || "table"}
        empty={
          <EmptyState
            title={isSelf ? t("noTasksSelf") : t("noTasksOther")}
            description={
              isSelf ? undefined : t("noTasksOtherHint", { member: label })
            }
            // A tab inside the member, not a page of its own: a smaller picture.
            visual={<TasksScene />}
            visualSize="md"
            // Only your own tasks are yours to start; tasks start from an agent.
            action={
              isSelf
                ? { label: tTasks("startTaskAction"), href: "/agents" }
                : undefined
            }
          />
        }
      />
    </div>
  );
}
