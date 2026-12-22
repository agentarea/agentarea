"use client";

import { useCallback, useEffect, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { TaskBrowserPane } from "@/components/Chat/TaskBrowserPane";
import {
  TaskConversation,
  type TaskConversationActivity,
} from "@/components/Chat/TaskConversation";
import { TaskFilePane } from "@/components/Chat/TaskFilePane";
import EmptyState from "@/components/EmptyState";
import NotFoundScene from "@/components/illustrations/NotFoundScene";
import { costBreakdown } from "@/components/TaskInfoPanel/costBreakdown";
import TaskInfoPanel from "@/components/TaskInfoPanel/TaskInfoPanel";
import TaskInfoPanelDock from "@/components/TaskInfoPanel/TaskInfoPanelDock";
import { Skeleton } from "@/components/ui/skeleton";
import { formatElapsed, parseSeconds } from "@/lib/elapsed";
import { listTaskArtifactsAction } from "@/lib/server-actions";
import { ScheduledRunNotice } from "./components/ScheduledRunNotice";
import { useTaskContext } from "./TaskContext";
import { useTaskSide } from "./useTaskSide";

export default function TaskDetailsPage() {
  const {
    task,
    requester,
    taskStatus,
    taskSummary,
    taskCost,
    policy,
    policyError,
    statusError,
    loading,
    error,
    refresh,
    browserId,
    setLiveStatus,
  } = useTaskContext();
  const t = useTranslations("TaskInfoPanel");
  const tTasks = useTranslations("TasksPage");
  const tCommon = useTranslations("Common");
  const locale = useLocale();
  const [, setRefreshing] = useState(false);
  // A file the conversation linked to, open beside it in place of the info panel.
  const [openFile, setOpenFile] = useState<string | null>(null);
  const [side, setSide] = useTaskSide();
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

  // What the task published, for the panel's list. Read again when the run
  // settles, since that is when an agent hands its files over.
  const [artifacts, setArtifacts] = useState<unknown[] | undefined>();
  const settled = streamStatus ?? task?.status;
  useEffect(() => {
    if (!task) return;
    let live = true;
    listTaskArtifactsAction(task.agent_id, task.id)
      .then((result) => {
        if (!live) return;
        // 404 is a task with nowhere artifacts were ever kept: none published.
        if (result.error && result.status !== 404) {
          console.error("Failed to list task artifacts", result.error);
          return;
        }
        setArtifacts(result.error ? [] : (result.data ?? []));
      })
      .catch((err: unknown) =>
        console.error("Failed to list task artifacts", err)
      );
    return () => {
      live = false;
    };
  }, [task, settled]);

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
  const elapsedMs =
    typeof durationMs === "number" && Number.isFinite(durationMs)
      ? durationMs
      : parseSeconds(taskStatus?.execution_time);
  let executionTime =
    elapsedMs != null ? formatElapsed(elapsedMs, locale) : "N/A";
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

  const breakdown = taskCost
    ? costBreakdown(
        taskCost,
        conversationActivity?.activitySummary?.subtasks ?? []
      )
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
            onOpenFile={(path) => {
              setOpenFile(path);
              void setSide(null);
            }}
          />
        </div>

        {side === "browser" && browserId ? (
          <TaskBrowserPane
            taskId={task.id}
            instanceId={browserId}
            onClose={() => setSide(null)}
          />
        ) : openFile ? (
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
                  agent_version: task.agent_version,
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
                artifacts={artifacts ?? taskStatus?.artifacts}
                totalCost={totalCost}
                costBreakdown={breakdown}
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
