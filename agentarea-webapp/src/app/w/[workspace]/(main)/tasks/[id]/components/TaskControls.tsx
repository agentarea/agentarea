"use client";

import { TaskRunControls } from "@/components/TaskRunControls";
import { useTaskContext } from "../TaskContext";

/** The task page's run controls, for the task its page shows. */
export function TaskControls() {
  const { task, taskStatus, liveStatus, refresh } = useTaskContext();
  if (!task) return null;
  return (
    <TaskRunControls
      agentId={task.agent_id}
      taskId={task.id}
      status={liveStatus ?? taskStatus?.status ?? task.status}
      paused={taskStatus?.paused === true}
      onChanged={(control) =>
        control === "cancel" || control === "retry" ? refresh() : undefined
      }
    />
  );
}
