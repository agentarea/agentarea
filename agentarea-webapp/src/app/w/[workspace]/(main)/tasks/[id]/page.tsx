"use client";

import { useCallback, useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import {
  TaskConversation,
  type TaskConversationActivity,
} from "@/components/Chat/TaskConversation";
import { TaskFilePane } from "@/components/Chat/TaskFilePane";
import EmptyState from "@/components/EmptyState";
import NotFoundScene from "@/components/illustrations/NotFoundScene";
import TaskInfoPanel from "@/components/TaskInfoPanel/TaskInfoPanel";
import TaskInfoPanelDock from "@/components/TaskInfoPanel/TaskInfoPanelDock";
import { Skeleton } from "@/components/ui/skeleton";
import { ScheduledRunNotice } from "./components/ScheduledRunNotice";
import { useTaskContext } from "./TaskContext";

export default function TaskDetailsPage() {
  const {
    task,
    requester,
    taskStatus,
    taskSummary,
    policy,
    policyError,
    statusError,
    loading,
    error,
    refresh,
    setLiveStatus,
  } = useTaskContext();
  const t = useTranslations("TaskInfoPanel");
  const tTasks = useTranslations("TasksPage");
  const tCommon = useTranslations("Common");
  const [, setRefreshing] = useState(false);
  // A file the conversation linked to, open beside it in place of the info panel.
  const [openFile, setOpenFile] = useState<string | null>(null);
  const [conversationActivity, setConversationActivity] =
    useState<TaskConversationActivity | null>(null);
  const streamStatus =
    conversationActivity &&
    !conversationActivity.eventsLoading &&
    !conversationActivity.eventsError
      ? conversationActivity.streamStatus
      : null;

  // The header's task controls sit in the layout; they follow the stream.
  useEffect(() => {
    setLiveStatus(streamStatus);
  }, [setLiveStatus, streamStatus]);
  useEffect(() => () => setLiveStatus(null), [setLiveStatus]);

  const handleActivityChange = useCallback(
    (activity: TaskConversationActivity) => setConversationActivity(activity),
    []
  );

  const handleRefresh = async () => {
    setRefreshing(true);
    await refresh();
    setRefreshing(false);
  };

  if (loading) {
    return (
      <div
        className="mx-auto w-full max-w-3xl space-y-4 p-4"
        aria-hidden="true"
      >
        {Array.from({ length: 5 }).map((_, index) => (
          <div
            key={index}
            className={`flex ${index % 2 ? "justify-end" : "justify-start"}`}
          >
            <Skeleton
              className={`h-16 rounded-lg ${index % 2 ? "w-1/2" : "w-2/3"}`}
            />
          </div>
        ))}
      </div>
    );
  }

  if (!error && !task) {
    return (
      <div className="px-4 py-5">
        <EmptyState
          title={tTasks("taskNotFound")}
          description={tTasks("taskNotFoundDescription")}
          visual={<NotFoundScene />}
          action={{ label: tTasks("backToTasks"), href: "/tasks" }}
        />
      </div>
    );
  }

  // Only a failed load reaches here: a missing task returned above.
  if (error || !task) {
    return (
      <div className="px-4 py-5">
        <EmptyState
          variant="error"
          title={tTasks("taskLoadFailed")}
          description={error || undefined}
          action={{ label: tCommon("retry"), onClick: handleRefresh }}
          additionAction={{ label: tTasks("backToTasks"), href: "/tasks" }}
        />
      </div>
    );
  }

  const currentStatus = streamStatus ?? (taskStatus?.status || task.status);
  const executionStatus =
    conversationActivity?.executionStatus ?? taskStatus?.execution_status;
  const durationMs = taskSummary?.duration_ms;
  const summaryExecutionTime =
    typeof durationMs === "number" && Number.isFinite(durationMs)
      ? `${(durationMs / 1000).toFixed(1)}s`
      : null;
  const reportedExecutionTime = taskStatus?.execution_time;
  let executionTime =
    summaryExecutionTime ??
    (reportedExecutionTime && reportedExecutionTime !== "N/A"
      ? reportedExecutionTime
      : "N/A");
  if (executionTime === "N/A" && currentStatus === "running") {
    executionTime = t("executionInProgress");
  } else if (
    executionTime === "N/A" &&
    currentStatus === "completed" &&
    executionStatus === "waiting"
  ) {
    executionTime = t("executionAwaitingFollowUp");
  }
  const startTime =
    currentStatus === "scheduled" && task.scheduled_at
      ? task.scheduled_at
      : taskStatus?.start_time || task.created_at || "";
  const endTime = taskStatus?.end_time;
  const rawCost =
    (taskStatus?.result as Record<string, unknown> | undefined)?.total_cost ??
    task.result?.total_cost;
  const totalCost =
    rawCost != null && !Number.isNaN(Number(rawCost)) ? Number(rawCost) : null;
  const rawBudget =
    policy?.budget?.run_budget_usd ?? task.parameters?.budget_usd;
  const budgetLimit =
    rawBudget != null && !Number.isNaN(Number(rawBudget))
      ? Number(rawBudget)
      : null;

  return (
    <>
      <div className="flex h-full w-full">
        <div className="flex h-full min-w-0 flex-1 flex-col">
          {currentStatus === "scheduled" && task.scheduled_at ? (
            <ScheduledRunNotice at={task.scheduled_at} />
          ) : null}
          <TaskConversation
            key={task.id}
            task={task}
            currentStatus={currentStatus}
            onActivityChange={handleActivityChange}
            onRefresh={refresh}
            onOpenFile={setOpenFile}
          />
        </div>

        {openFile ? (
          <TaskFilePane
            agentId={task.agent_id}
            taskId={task.id}
            path={openFile}
            onClose={() => setOpenFile(null)}
          />
        ) : (
          <TaskInfoPanelDock
            storageKey="task-info-panel"
            panel={
              <TaskInfoPanel
                task={{
                  id: task.id,
                  description: task.description || "",
                  agent_id: task.agent_id,
                  agent_name: task.agent_name,
                  agent_description: task.agent_description,
                  created_at: task.created_at || "",
                  execution_id: task.execution_id || null,
                  result: task.result,
                  provenance: task.provenance,
                  requester,
                }}
                currentStatus={currentStatus}
                executionStatus={executionStatus}
                isActive={currentStatus === "running"}
                startTime={startTime}
                endTime={endTime}
                executionTime={executionTime}
                activitySummary={conversationActivity?.activitySummary}
                artifacts={taskStatus?.artifacts}
                totalCost={totalCost}
                budgetLimit={budgetLimit}
                policy={policy}
                policyError={policyError}
                statusError={statusError}
              />
            }
          />
        )}
      </div>
    </>
  );
}
