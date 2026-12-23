"use client";

import {
  Fragment,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useTranslations } from "next-intl";
import type { TaskArtifactItem } from "@/api/client/types.gen";
import {
  ApprovalDecisionCard,
  type ApprovalDecisionResult,
} from "@/components/Approvals/ApprovalDecisionCard";
import ActivityGroup from "@/components/Chat/ActivityGroup";
import {
  buildActivitySegments,
  shouldRenderConversationFallback,
  transcriptShowsTerminalMessage,
  withoutRunInput,
} from "@/components/Chat/activityView";
import { ChatInputArea } from "@/components/Chat/componets/ChatInputArea";
import { ScrollToBottomButton } from "@/components/Chat/componets/ScrollToBottomButton";
import { TaskResultMessage } from "@/components/Chat/componets/TaskResultMessage";
import { UserMessage as UserMessageComponent } from "@/components/Chat/componets/UserMessage";
import { ContinuationGrantForm } from "@/components/Chat/ContinuationGrantForm";
import { useA2UIActions } from "@/components/Chat/hooks/useA2UIActions";
import { useFileUpload } from "@/components/Chat/hooks/useFileUpload";
import { useScrollManagement } from "@/components/Chat/hooks/useScrollManagement";
import {
  messagesFrom,
  unshownMessages,
  type SentMessage,
} from "@/components/Chat/sentMessages";
import {
  linkedTaskFiles,
  publishedByRun,
  publishedFile,
  runEnds,
  segmentRuns,
} from "@/components/Chat/turnFiles";
import type {
  A2UIActionHandler,
  HumanInputSecretValue,
} from "@/components/Chat/types";
import { deliverTaskMessage } from "@/components/Chat/utils/deliverTaskMessage";
import { continuesClosedConversation } from "@/components/Chat/utils/routeComposerMessage";
import EmptyState from "@/components/EmptyState";
import FormError from "@/components/FormError";
import { LoadingSpinner } from "@/components/LoadingSpinner";
import { buildActivitySummary } from "@/components/TaskInfoPanel/buildActivitySummary";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { useAuth } from "@/hooks/useAuth";
import { useTaskActions } from "@/hooks/useTaskActions";
import {
  useWorkspaceRouter,
  useWorkspaceSlug,
} from "@/hooks/useWorkspaceNavigation";
import type { TaskWithAgent } from "@/lib/api";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { apiProxyUrl } from "@/lib/api-proxy-url";
import { latestContinuationReason } from "@/lib/continuation";
import type { Part } from "@/lib/events/contract";
import { ArtifactFileList } from "@/lib/events/parts/ArtifactFileList";
import { PartRenderer } from "@/lib/events/parts/PartRenderer";
import {
  TaskFileLinkContext,
  TaskFileOpenContext,
  TaskFileUrlContext,
  TaskLinkOpenContext,
  TaskPublishedFileUrlContext,
} from "@/lib/events/parts/TaskFileUrl";
import { useTaskEvents } from "@/lib/events/useTaskEvents";
import { listTaskArtifactsAction } from "@/lib/server-actions";
import { getTaskStatusPresentation } from "@/lib/status";
import { taskSandboxFileUrl } from "@/lib/task-files";
import { prefixWorkspaceHref } from "@/lib/workspace-routes";

const QUEUEABLE_STATUSES = [
  "running",
  "paused",
  "waiting_for_infrastructure",
  "blocked",
  "completed",
];

export type TaskConversationTask = Pick<TaskWithAgent, "id" | "agent_id"> &
  Partial<
    Pick<TaskWithAgent, "description" | "agent_name" | "status" | "created_at">
  > & {
    /** Who gave the task; its first message carries their avatar. */
    created_by: string | null;
    /** What the run recorded as its result: the answer when the transcript has none. */
    result?: unknown;
  };

export interface TaskConversationActivity {
  parts: Part[];
  streamStatus: string;
  /** Null until the event history has told what the run is doing. */
  executionStatus: "running" | "waiting" | "finished" | null;
  activitySummary: ReturnType<typeof buildActivitySummary>;
  terminalMessage: string | null;
  eventsLoading: boolean;
  eventsError: string | null;
}

interface TaskConversationProps {
  task: TaskConversationTask;
  currentStatus?: string | null;
  fallback?: React.ReactNode;
  onActivityChange?: (activity: TaskConversationActivity) => void;
  onRefresh?: () => Promise<void> | void;
  onA2UIAction?: A2UIActionHandler;
  /**
   * Resolve the pending approval. Defaults to the task's own resolve action;
   * the inbox passes its own so the decision also updates its queue.
   */
  onDecideApproval?: (
    escalationId: string,
    approved: boolean,
    comment: string
  ) => Promise<ApprovalDecisionResult>;
  /** Open a file of the task beside the conversation; without it a file link
   * goes to the task's Files tab. */
  onOpenFile?: (path: string) => void;
  /** Open a web link in the task's browser; without it a link opens a tab of
   * the reader's own. */
  onOpenLink?: (url: string) => void;
  /** Stop on the send button while the agent works, for a host with no
   * header to hold the task's controls. */
  withControls?: boolean;
  /** One conversation that never ends: every message continues this task,
   * finished or not, instead of starting a new one. */
  continuous?: boolean;
}

export function TaskConversation({
  task,
  currentStatus,
  fallback,
  onActivityChange,
  onRefresh,
  onA2UIAction,
  onDecideApproval,
  onOpenFile,
  onOpenLink,
  withControls = false,
  continuous = false,
}: TaskConversationProps) {
  const router = useWorkspaceRouter();
  const workspaceSlug = useWorkspaceSlug();
  const taskFileUrl = useCallback(
    (path: string) =>
      taskSandboxFileUrl(task.agent_id, task.id, path, workspaceSlug),
    [task.agent_id, task.id, workspaceSlug]
  );
  const taskFileLink = useCallback(
    (path: string) =>
      prefixWorkspaceHref(
        `/tasks/${encodeURIComponent(task.id)}/files?file=${encodeURIComponent(path)}`,
        workspaceSlug
      ),
    [task.id, workspaceSlug]
  );
  const t = useTranslations("Chat.errors");
  const tc = useTranslations("Chat.conversation");
  const [chatInput, setChatInput] = useState("");
  const [sendingMessage, setSendingMessage] = useState(false);
  const [sentMessages, setSentMessages] = useState<SentMessage[]>([]);
  const { user } = useAuth();
  const userId = user?.id ?? null;
  const [composerError, setComposerError] = useState<string | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const {
    selectedFiles,
    fileInputRef,
    handleFileSelect,
    removeFile,
    openFileDialog,
    clearFiles,
  } = useFileUpload();

  const {
    parts,
    timeline,
    executionStatus,
    isInteractionClosed,
    status: streamStatus,
    pendingForm,
    terminalMessage,
    completedRuns,
    loading: eventsLoading,
    error: eventsError,
    refresh: refreshEvents,
    follow,
  } = useTaskEvents(task.agent_id, task.id, {
    includeHistory: true,
    autoConnect: true,
  });
  const actions = useTaskActions(task.agent_id, task.id);
  // A message sent into this task shows at once; the run's own event for it
  // takes its place when it arrives, which for a finished run is a restart.
  const unshown = useMemo(
    () => unshownMessages(sentMessages, parts, userId),
    [parts, sentMessages, userId]
  );
  const [stopping, setStopping] = useState(false);
  const { dispatchAction, error: a2uiError } = useA2UIActions(
    task.agent_id,
    task.id
  );
  const dispatchA2UIAction = onA2UIAction ?? dispatchAction;
  const activitySummary = useMemo(
    () => buildActivitySummary(parts, parts.length),
    [parts]
  );
  const activitySegments = useMemo(
    () =>
      buildActivitySegments(
        task.description ? withoutRunInput(parts) : parts,
        completedRuns
      ),
    [completedRuns, parts, task.description]
  );
  // What the task published, as its Artifacts tab lists it; read again as
  // each run ends, which is when a run's files have been published.
  const [artifacts, setArtifacts] = useState<TaskArtifactItem[]>([]);
  const endedRuns = completedRuns.length;
  useEffect(() => {
    if (endedRuns === 0) return;
    let cancelled = false;
    void (async () => {
      try {
        const result = await listTaskArtifactsAction(task.agent_id, task.id);
        if (cancelled) return;
        // 404 is a task with nowhere artifacts were ever kept: none published.
        if (result.error && result.status !== 404) {
          console.error("Failed to list task artifacts", result.error);
          return;
        }
        setArtifacts(result.error ? [] : (result.data ?? []));
      } catch (err) {
        if (!cancelled) console.error("Failed to list task artifacts", err);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [endedRuns, task.agent_id, task.id]);
  const filesByRun = useMemo(
    () => publishedByRun(artifacts, completedRuns),
    [artifacts, completedRuns]
  );
  const segmentOwners = useMemo(
    () => segmentRuns(activitySegments, completedRuns),
    [activitySegments, completedRuns]
  );
  const runEndIndexes = useMemo(() => runEnds(segmentOwners), [segmentOwners]);
  const publishedFileUrl = useCallback(
    (path: string, endedAt?: string | null) => {
      const file = publishedFile(artifacts, path, endedAt);
      return file ? apiProxyUrl(file.download_url) : null;
    },
    [artifacts]
  );
  const historyReady = !eventsLoading && !eventsError;
  const streamKnown = historyReady && (parts.length > 0 || timeline.length > 0);
  const status = streamKnown
    ? streamStatus
    : currentStatus || task.status || "";
  const isActive =
    QUEUEABLE_STATUSES.includes(status) || status === "waiting_for_input";
  const agentName = task.agent_name || tc("agentFallback");
  const terminalKind = getTaskStatusPresentation(streamStatus).kind;
  const showTerminalMessage =
    streamStatus !== "completed" &&
    !!terminalMessage &&
    !transcriptShowsTerminalMessage(activitySegments, terminalMessage);
  const {
    messagesContainerRef,
    messagesEndRef,
    handleScroll,
    isAtBottom,
    scrollToBottom,
    checkIfAtBottom,
  } = useScrollManagement({
    messagesCount: parts.length + (terminalMessage ? 1 : 0),
  });

  useEffect(() => {
    onActivityChange?.({
      parts,
      streamStatus: status,
      executionStatus: streamKnown ? executionStatus : null,
      activitySummary,
      terminalMessage,
      eventsLoading,
      eventsError,
    });
  }, [
    activitySummary,
    eventsError,
    eventsLoading,
    executionStatus,
    onActivityChange,
    parts,
    status,
    streamKnown,
    terminalMessage,
  ]);

  const handleFormSubmit = useCallback(
    async (
      inputRequestId: string,
      answers: Record<string, unknown>,
      secrets: Record<string, HumanInputSecretValue>
    ) => {
      setComposerError(null);
      const result = await actions.submitInput(
        inputRequestId,
        answers,
        secrets
      );
      if (result.error) {
        setComposerError(apiErrorMessage(result, t("submitResponseFailed")));
      }
    },
    [actions, t]
  );

  const stopRun = async () => {
    setStopping(true);
    setComposerError(null);
    try {
      const result = await actions.cancel();
      if (result.error) {
        setComposerError(apiErrorMessage(result, t("stopFailed")));
      }
    } finally {
      setStopping(false);
    }
  };

  const handleSendMessage = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!historyReady) return;
    const message = chatInput.trim();
    if ((!message && selectedFiles.length === 0) || sendingMessage) return;

    setSendingMessage(true);
    setComposerError(null);
    const resumes = continuesClosedConversation({
      status: streamStatus,
      executionStatus,
    });
    const answersInput = pendingForm?.eventType === "input.request";
    const queueOnCurrentTask =
      continuous ||
      resumes ||
      (executionStatus !== "finished" && QUEUEABLE_STATUSES.includes(status));
    const echo: SentMessage | null =
      message && queueOnCurrentTask && !answersInput
        ? {
            id: `sent-${Date.now()}`,
            content: message,
            sentAt: new Date().toISOString(),
            after: messagesFrom(parts, userId),
          }
        : null;
    if (echo) setSentMessages((current) => [...current, echo]);
    const unsend = () => {
      if (echo)
        setSentMessages((current) => current.filter((m) => m.id !== echo.id));
    };
    try {
      const delivery = await deliverTaskMessage({
        actions,
        files: selectedFiles,
        message,
        pendingInputId: answersInput ? pendingForm.partId : undefined,
        queueOnCurrentTask,
      });
      if (delivery.route !== "queue" || delivery.error) unsend();
      if (delivery.route === "followup" && !delivery.taskId) {
        setComposerError(apiErrorMessage(delivery, t("createTaskFailed")));
        return;
      }
      if (delivery.route === "input" && delivery.error) {
        setComposerError(apiErrorMessage(delivery, t("submitResponseFailed")));
        return;
      }
      if (delivery.route === "queue" && delivery.error) {
        setComposerError(apiErrorMessage(delivery, t("sendFailed")));
        return;
      }

      setChatInput("");
      clearFiles();
      if (delivery.route === "queue" && resumes) follow();
      if (delivery.route === "followup" && delivery.taskId) {
        router.push(`/tasks/${delivery.taskId}`);
      }
    } catch (error) {
      unsend();
      console.error("Failed to send message", error);
      setComposerError(`${t("sendFailed")}: ${formatApiError(error)}`);
    } finally {
      setSendingMessage(false);
    }
  };

  const pendingApproval =
    pendingForm?.eventType === "approval.requested" &&
    !isInteractionClosed(pendingForm)
      ? pendingForm
      : null;
  const decideApproval = (approved: boolean, comment: string) => {
    if (!pendingApproval) return Promise.resolve();
    return onDecideApproval
      ? onDecideApproval(pendingApproval.partId, approved, comment)
      : actions.resolveEscalation(pendingApproval.partId, approved, comment);
  };

  return (
    <div className="flex h-full min-h-0 w-full flex-col">
      <div className="relative flex min-h-0 flex-1 flex-col">
        <div
          ref={messagesContainerRef}
          onScroll={handleScroll}
          className="relative min-h-0 flex-1 overflow-auto"
        >
          <div className="pointer-events-none absolute inset-0 bg-[url('/lines.png')] bg-[size:450px_450px] bg-center bg-repeat opacity-[0.025] dark:bg-[url('/lines-dark.png')]" />
          <div className="relative z-10 mx-auto w-full max-w-3xl space-y-4 px-4 py-6 md:px-6">
            {task.description && (
              <UserMessageComponent
                id={`task-${task.id}-desc`}
                content={task.description}
                timestamp={task.created_at || ""}
                authorId={task.created_by}
              />
            )}
            {eventsError && !parts.length ? (
              <div className="py-6">
                <EmptyState
                  title={t("errorLoadingConversation")}
                  description={eventsError}
                  variant="error"
                  additionAction={{
                    label: tc("tryAgain"),
                    onClick: refreshEvents,
                  }}
                />
              </div>
            ) : eventsLoading && !parts.length ? (
              <div
                className="space-y-4 py-2"
                aria-label={tc("loadingHistory")}
                role="status"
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
            ) : eventsLoading ? (
              <div className="flex items-center justify-center py-8">
                <LoadingSpinner />
              </div>
            ) : null}
            {eventsError && parts.length > 0 && (
              <div
                role="alert"
                className="flex items-center justify-between gap-3 rounded-lg border border-destructive/20 bg-destructive/5 px-3 py-2 text-xs text-destructive"
              >
                <span>{eventsError}</span>
                <Button size="xs" variant="ghost" onClick={refreshEvents}>
                  {tc("tryAgain")}
                </Button>
              </div>
            )}
            <TaskFileUrlContext.Provider value={taskFileUrl}>
              <TaskFileLinkContext.Provider value={taskFileLink}>
                <TaskFileOpenContext.Provider value={onOpenFile ?? null}>
                  <TaskLinkOpenContext.Provider value={onOpenLink ?? null}>
                    <TaskPublishedFileUrlContext.Provider
                      value={publishedFileUrl}
                    >
                      {activitySegments.map((segment, index) => {
                        const run = segmentOwners[index];
                        const linked =
                          segment.kind === "answer" &&
                          typeof segment.part.data.content === "string"
                            ? linkedTaskFiles(segment.part.data.content)
                            : null;
                        // A file the message links to shows there already.
                        const files =
                          run && runEndIndexes.has(index)
                            ? (filesByRun.get(run.id) ?? []).filter(
                                (file) => !linked?.has(file.path)
                              )
                            : [];
                        return (
                          <Fragment
                            key={
                              segment.kind === "work"
                                ? segment.run.id
                                : segment.part.partId
                            }
                          >
                            {segment.kind === "work" ? (
                              <ActivityGroup
                                run={segment.run}
                                onFormSubmit={handleFormSubmit}
                                isInteractionClosed={isInteractionClosed}
                                onA2UIAction={dispatchA2UIAction}
                                paused={streamStatus === "paused"}
                              />
                            ) : segment.kind === "answer" && run ? (
                              // The answer's links open the files as its run left them.
                              <TaskPublishedFileUrlContext.Provider
                                value={(path) =>
                                  publishedFileUrl(path, run.endedAt)
                                }
                              >
                                <PartRenderer
                                  part={segment.part}
                                  interactionClosed={isInteractionClosed(
                                    segment.part
                                  )}
                                  onFormSubmit={handleFormSubmit}
                                  onA2UIAction={dispatchA2UIAction}
                                />
                              </TaskPublishedFileUrlContext.Provider>
                            ) : (
                              <PartRenderer
                                part={segment.part}
                                interactionClosed={isInteractionClosed(
                                  segment.part
                                )}
                                onFormSubmit={handleFormSubmit}
                                onA2UIAction={dispatchA2UIAction}
                                appFolded={
                                  segment.kind === "app" && segment.folded
                                }
                              />
                            )}
                            {files.length > 0 && (
                              <ArtifactFileList
                                className="px-2"
                                label={tc("publishedFiles", {
                                  count: files.length,
                                })}
                                files={files.map((file) => ({
                                  path: file.path,
                                  href: apiProxyUrl(file.download_url),
                                  mimeType: file.content_type,
                                }))}
                              />
                            )}
                          </Fragment>
                        );
                      })}
                    </TaskPublishedFileUrlContext.Provider>
                  </TaskLinkOpenContext.Provider>
                </TaskFileOpenContext.Provider>
              </TaskFileLinkContext.Provider>
            </TaskFileUrlContext.Provider>
            {unshown.map((sent) => (
              <div key={sent.id} className="opacity-60">
                <UserMessageComponent
                  id={sent.id}
                  content={sent.content}
                  timestamp={sent.sentAt}
                  authorId={userId}
                />
              </div>
            ))}
            {showTerminalMessage && (
              <StatusIndicator kind={terminalKind}>
                {terminalMessage}
              </StatusIndicator>
            )}
            {!eventsLoading &&
              parts.length === 0 &&
              !terminalMessage &&
              !fallback && (
                <div className="flex items-center justify-center py-8 text-sm text-muted-foreground">
                  {tc("noExecutionEvents")}
                </div>
              )}
            {!eventsError &&
              shouldRenderConversationFallback(
                eventsLoading,
                activitySegments
              ) && (
                <>
                  <TaskResultMessage
                    id={`task-${task.id}-result`}
                    agentId={task.agent_id}
                    result={task.result}
                    agentName={task.agent_name}
                  />
                  {fallback}
                </>
              )}
            <div ref={messagesEndRef} />
          </div>
        </div>
        <ScrollToBottomButton
          visible={!isAtBottom}
          onScrollToBottom={() => {
            scrollToBottom();
            requestAnimationFrame(checkIfAtBottom);
          }}
        />
      </div>

      <div className="shrink-0 bg-background">
        <div className="mx-auto w-full max-w-3xl px-4 py-3 md:px-6">
          {pendingApproval && (
            <div className="mb-3">
              <ApprovalDecisionCard
                key={pendingApproval.partId}
                agentId={task.agent_id}
                taskId={task.id}
                escalationId={pendingApproval.partId}
                toolName={
                  typeof pendingApproval.data.tool_name === "string"
                    ? pendingApproval.data.tool_name
                    : null
                }
                onDecide={decideApproval}
              />
            </div>
          )}
          {status === "waiting_for_continuation" ? (
            <ContinuationGrantForm
              taskId={task.id}
              failureReason={latestContinuationReason(timeline)}
              onContinued={onRefresh}
            />
          ) : (
            <div>
              {(composerError || a2uiError) && (
                <div className="mb-2 space-y-2">
                  {composerError && <FormError>{composerError}</FormError>}
                  {a2uiError && <FormError>{a2uiError}</FormError>}
                </div>
              )}
              <ChatInputArea
                input={chatInput}
                onInputChange={(event) => {
                  setChatInput(event.target.value);
                  setComposerError(null);
                }}
                onSubmit={handleSendMessage}
                isLoading={sendingMessage}
                isSubmitDisabled={!historyReady}
                placeholder={
                  isActive
                    ? tc("messagePlaceholder", { agent: agentName })
                    : tc("followUpPlaceholder", { agent: agentName })
                }
                selectedFiles={selectedFiles}
                onRemoveFile={removeFile}
                onOpenFileDialog={openFileDialog}
                onFileSelect={handleFileSelect}
                attachmentNotice={tc("attachmentNotice", { agent: agentName })}
                fileInputRef={fileInputRef}
                textareaRef={textareaRef}
                // While the agent works the send button stops it; typing turns
                // it back into send, and the message joins the run.
                onStop={
                  withControls &&
                  executionStatus === "running" &&
                  !chatInput.trim() &&
                  selectedFiles.length === 0
                    ? stopRun
                    : undefined
                }
                isStopping={stopping}
                variant="centered"
                rows={1}
                onKeyDown={(event) => {
                  if (event.key === "Enter" && !event.shiftKey) {
                    event.preventDefault();
                    if (historyReady) void handleSendMessage(event);
                  }
                }}
              />
              {!historyReady && (
                <p
                  role="status"
                  className="px-1 pt-1.5 text-[11px] leading-4 text-muted-foreground"
                >
                  {eventsError
                    ? tc("historyUnavailable")
                    : tc("historyLoading")}
                </p>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

export default TaskConversation;
