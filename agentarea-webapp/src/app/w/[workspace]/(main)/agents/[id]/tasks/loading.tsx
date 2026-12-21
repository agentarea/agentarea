import { getTranslations } from "next-intl/server";
import { taskColumnLayout } from "@/app/w/[workspace]/(main)/tasks/components/taskColumns";
import TasksSkeleton from "@/app/w/[workspace]/(main)/tasks/components/TasksSkeleton";
import { ContentSubheader } from "@/components/ContentBlock/ContentBlock";

export default async function Loading() {
  const t = await getTranslations("TasksPage");
  return (
    <div className="flex h-full flex-col overflow-hidden">
      <ContentSubheader>{null}</ContentSubheader>
      <div className="h-full overflow-auto px-4 py-5">
        <TasksSkeleton
          viewMode="table"
          columns={taskColumnLayout(t, { showAgent: false })}
        />
      </div>
    </div>
  );
}
