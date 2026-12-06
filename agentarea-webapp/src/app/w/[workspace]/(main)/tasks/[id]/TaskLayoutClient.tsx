"use client";

import type { TaskCost } from "@/api/client/types.gen";
import ContentBlock from "@/components/ContentBlock/ContentBlock";
import type { TaskRequester } from "@/components/TaskInfoPanel/types";
import { TaskControls } from "./components/TaskControls";
import TaskSubheader from "./components/TaskSubheader";
import { TaskProvider, useTaskContext } from "./TaskContext";

interface TaskLayoutClientProps {
  taskId: string;
  tasksTitle: string;
  initialTask?: unknown;
  initialError?: string | null;
  requester: TaskRequester | null;
  cost: TaskCost | null;
  children: React.ReactNode;
}

function TaskLayoutContent({
  taskId,
  tasksTitle,
  children,
}: {
  taskId: string;
  tasksTitle: string;
  children: React.ReactNode;
}) {
  const { task } = useTaskContext();

  // Create breadcrumbs dynamically
  const breadcrumb: { label: string; href?: string }[] = [
    { label: tasksTitle, href: "/tasks" },
  ];

  // Only add agent name and task description if they are available
  if (task?.agent_name) {
    breadcrumb.push({
      label: task.agent_name,
      href: `/agents/${task.agent_id}`,
    });
  }

  if (task?.description) {
    breadcrumb.push({
      label: task.description,
    });
  }

  return (
    <ContentBlock
      header={{
        breadcrumb,
        controls: <TaskControls />,
      }}
      subheader={<TaskSubheader taskId={taskId} />}
      className="p-0"
    >
      <div className="h-full">{children}</div>
    </ContentBlock>
  );
}

export default function TaskLayoutClient({
  taskId,
  tasksTitle,
  initialTask,
  initialError,
  requester,
  cost,
  children,
}: TaskLayoutClientProps) {
  return (
    <TaskProvider
      taskId={taskId}
      initialTask={initialTask}
      initialError={initialError}
      requester={requester}
      cost={cost}
    >
      <TaskLayoutContent taskId={taskId} tasksTitle={tasksTitle}>
        {children}
      </TaskLayoutContent>
    </TaskProvider>
  );
}
