"use client";

import { TaskRunControls } from "@/components/TaskRunControls";
import { useTaskContext } from "../TaskContext";
import { TaskBrowserButton } from "./TaskBrowserButton";

/** The task page's run controls, for the task its page shows. */
export function TaskControls() {
  const { task, taskStatus, liveStatus, refresh } = useTaskContext();
  if (!task) return null;
  return (
    <div className="flex min-w-0 items-center gap-1.5">
      <TaskBrowserButton />
      <TaskRunControls
        agentId={task.agent_id}
        taskId={task.id}
        status={liveStatus ?? taskStatus?.status ?? task.status}
        paused={taskStatus?.paused === true}
        onChanged={(control) =>
          control === "cancel" || control === "retry" ? refresh() : undefined
        }
      />
    </div>
  );
}
