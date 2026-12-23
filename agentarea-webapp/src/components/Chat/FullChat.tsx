"use client";

import React from "react";
import { useTranslations } from "next-intl";
import type {
  AgentClientSummary,
  PolicyDocument,
} from "@/api/client/types.gen";
import { createTask, scheduleTask } from "@/components/actions";
import FormError from "@/components/FormError";
import type { TaskResourceRef } from "@/components/ResourcePicker/TaskResourceAttach";
import { useAuth } from "@/hooks/useAuth";
import { useMentions } from "@/hooks/useMentions";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { runsOn, type RunOptions } from "@/lib/run-targets";
import { cn } from "@/lib/utils";
import { extractPlainText, formatTextForTextarea } from "@/utils/mentions";
import { AgentRunPicker } from "./componets/AgentRunPicker";
import {
  BadgeSuggestions,
  BadgeSuggestionsSkeleton,
} from "./componets/BadgeSuggestions";
import type { BadgeSuggestion } from "./componets/BadgeSuggestions";
import { ChatInputArea } from "./componets/ChatInputArea";
import { useFileUpload } from "./hooks/useFileUpload";
import {
  TaskConversation,
  type TaskConversationTask,
} from "./TaskConversation";
import { uploadAttachments } from "./utils/uploadAttachments";

/** What the runtime needs to look a resource up; the rest is presentation. */
const toRunRef = ({ id, name, allowedTools }: TaskResourceRef) => ({
  id,
  ...(name ? { name } : {}),
  ...(allowedTools ? { allowed_tools: allowedTools } : {}),
});

export interface Agent {
  id: string;
  name: string;
  description?: string | null;
  icon?: string | null;
  modelId?: string | null;
  client?: AgentClientSummary | null;
  /** Set when the agent stands for a harness itself: the task goes to that CLI with no agent configured. */
  harnessClientId?: string | null;
  /** The workspace's built-in AgentArea agent. */
  isPlatform?: boolean;
  /** Set when a model was picked rather than an agent: the built-in agent runs the task on it. */
  modelOverrideId?: string | null;
}

export interface ProjectOption {
  id: string;
  name: string;
  description?: string | null;
}

export interface TaskPolicyRule {
  id: string;
  target: string;
  effect: string;
  params: Record<string, unknown>;
}

export interface TaskPolicyOption {
  id: string;
  name: string;
  description?: string | null;
  policy?: TaskPolicyRule;
}

type TaskPolicyDocument = PolicyDocument;

function buildTaskPolicyDocument(
  rule: TaskPolicyRule | undefined
): TaskPolicyDocument | undefined {
  if (!rule) return undefined;

  const params = rule.params ?? {};
  const document: TaskPolicyDocument = {};

  if (rule.effect === "cap" && rule.target === "tokens") {
    document.tokens = {
      max_tokens: toNullableNumber(params.max_tokens),
      max_tokens_per_call: toNullableNumber(params.max_tokens_per_call),
    };
  }

  if (rule.effect === "cap" && rule.target === "spend") {
    const amount = toNullableMoney(params.amount_usd);
    document.budget =
      params.period === "run"
        ? { run_budget_usd: amount }
        : { monthly_spend_cap_usd: amount };
  }

  if (rule.effect === "cap" && rule.target === "service") {
    document.budget = {
      service_budget_usd: toNullableMoney(params.amount_usd),
    };
  }

  if (rule.target.startsWith("tool:")) {
    const toolName = rule.target.slice("tool:".length);
    if (rule.effect === "deny") {
      document.tools = { denied: [toolName] };
    }
    if (rule.effect === "allow") {
      document.tools = { allowed: [toolName] };
    }
    if (rule.effect === "approval") {
      document.approval = {
        requires_human_approval: true,
        approvers: toStringArray(params.approvers),
      };
    }
  }

  if (rule.effect === "approval" && rule.target === "*") {
    document.approval = {
      requires_human_approval: true,
      approvers: toStringArray(params.approvers),
    };
  }

  if (rule.effect === "safety" && rule.target === "content") {
    document.content_safety = {
      prompt_injection_detection_enabled: Boolean(params.prompt_injection),
    };
  }

  return Object.keys(document).length > 0 ? document : undefined;
}

function toNullableNumber(value: unknown): number | null {
  if (typeof value === "number" && Number.isFinite(value)) return value;
  if (typeof value === "string" && value.trim() !== "") {
    const parsed = Number(value);
    return Number.isFinite(parsed) ? parsed : null;
  }
  return null;
}

function toNullableMoney(value: unknown): string | number | null {
  if (typeof value === "number" && Number.isFinite(value)) return value;
  if (typeof value === "string" && value.trim() !== "") return value;
  return null;
}

function toStringArray(value: unknown): string[] {
  return Array.isArray(value) ? value.map(String).filter(Boolean) : [];
}

interface FullChatProps {
  agent: Agent;
  availableAgents?: Agent[];
  onAgentChange?: (agent: Agent) => void;
  availableProjects?: ProjectOption[];
  availableTaskPolicies?: TaskPolicyOption[];
  /** The models and runners a run can be sent to instead of where its agent runs. */
  runOptions?: RunOptions | null;
  startCentered?: boolean;
  /**
   * Drop the page gutters around the composer so it sits flush in a host that
   * draws its own frame, like the quick-task dialog.
   */
  embedded?: boolean;
  /** Called once the first message created the task the chat now shows. */
  onTaskCreated?: (taskId: string) => void;
  className?: string;
  placeholder?: string;
  welcomeComponent?: React.ReactNode;
  badgeSuggestions?: BadgeSuggestion[] | Promise<BadgeSuggestion[]>;
  /** Text the composer opens with, e.g. a saved task's. */
  initialInput?: string;
  /** Connections already attached when the composer opens, e.g. from "Try in chat". */
  initialConnections?: TaskResourceRef[];
  /** Added to the parameters of the task the first message creates. */
  parameters?: Record<string, unknown>;
  /** The task it creates is one endless conversation, see TaskConversation. */
  continuous?: boolean;
}

/**
 * A new task for an agent: the composer, with what the task starts with (agent,
 * folder, policy, tools, a time to run it). Once the first message creates the
 * task, the chat is that task's conversation, the same one its page shows.
 */
export default function FullChat({
  agent,
  availableAgents,
  onAgentChange,
  startCentered = false,
  embedded = false,
  placeholder,
  welcomeComponent,
  onTaskCreated,
  className,
  badgeSuggestions,
  availableProjects = [],
  availableTaskPolicies = [],
  runOptions,
  initialInput = "",
  initialConnections = [],
  parameters,
  continuous = false,
}: FullChatProps) {
  const t = useTranslations("Chat");
  const { user } = useAuth();
  const router = useWorkspaceRouter();
  const [task, setTask] = React.useState<TaskConversationTask | null>(null);

  const [isLoading, setIsLoading] = React.useState(false);
  const [composerError, setComposerError] = React.useState<string | null>(null);
  const [input, setInput] = React.useState(initialInput); // Stores @[agentId:agentName] format
  const [inputDisplay, setInputDisplay] = React.useState(initialInput); // Stores @agentName for display
  const [selectedProjectId, setSelectedProjectId] = React.useState<
    string | null
  >(null);
  const [selectedTaskPolicyId, setSelectedTaskPolicyId] = React.useState<
    string | null
  >(null);
  const [taskConnections, setTaskConnections] =
    React.useState<TaskResourceRef[]>(initialConnections);
  const [taskSkills, setTaskSkills] = React.useState<TaskResourceRef[]>([]);
  const [scheduledAt, setScheduledAt] = React.useState<Date | null>(null);
  const where = runOptions
    ? runsOn(
        { modelId: agent.modelId ?? null, client: agent.client ?? null },
        runOptions
      )
    : null;
  const offlineRunner =
    where?.on === "runner" && !where.runner.online ? where.runner.name : null;
  const textareaRef = React.useRef<HTMLTextAreaElement>(null);
  const cardContainerRef = React.useRef<HTMLDivElement>(null);

  // Typing is what this screen is for: the cursor waits in the composer, after
  // any text a link put there.
  React.useEffect(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.focus();
    el.setSelectionRange(el.value.length, el.value.length);
  }, []);

  const {
    selectedFiles,
    fileInputRef,
    handleFileSelect,
    removeFile,
    openFileDialog,
  } = useFileUpload();

  // Mention functionality
  const {
    showMentions,
    mentionPosition,
    filteredAgents,
    selectedMentionIndex,
    mentionMenuRef,
    handleInputChange: handleMentionInputChange,
    handleAgentSelect,
    handleKeyDown: handleMentionKeyDown,
  } = useMentions({
    textareaRef,
    containerRef: cardContainerRef,
    onMentionInsert: (newText, newCursorPosition) => {
      setInput(newText);
      const displayText = formatTextForTextarea(newText);
      setInputDisplay(displayText);

      setTimeout(() => {
        if (textareaRef.current) {
          const displayCursorPos = formatTextForTextarea(
            newText.substring(0, newCursorPosition)
          ).length;
          textareaRef.current.setSelectionRange(
            displayCursorPos,
            displayCursorPos
          );
          textareaRef.current.focus();
        }
      }, 0);
    },
  });

  // Badge click handler
  const handleBadgeClick = (text: string) => {
    // A row may carry an agent mention in storage form, @[id:name]: keep that
    // in `input` and show it as @name, exactly as picking it from the @ menu.
    const display = formatTextForTextarea(text);
    setInput(text);
    setInputDisplay(display);

    setTimeout(() => {
      if (textareaRef.current) {
        textareaRef.current.focus();
        const length = display.length;
        textareaRef.current.setSelectionRange(length, length);

        if (display.endsWith("@")) {
          const syntheticEvent = {
            target: {
              value: display,
              selectionStart: length,
            },
          } as React.ChangeEvent<HTMLTextAreaElement>;
          handleMentionInputChange(syntheticEvent);
        }
      }
    }, 0);
  };

  // Handle input change
  const handleInputChange = (e: React.ChangeEvent<HTMLTextAreaElement>) => {
    const displayValue = e.target.value;
    setInputDisplay(displayValue);
    setComposerError(null);

    // Convert display value back to storage format
    const mentionsInInput = input.match(/@\[[^\]]+\]/g) || [];

    const replacementMap = new Map<string, string>();
    mentionsInInput.forEach((mentionWithId) => {
      const mentionDisplay = formatTextForTextarea(mentionWithId);
      if (!replacementMap.has(mentionDisplay)) {
        replacementMap.set(mentionDisplay, mentionWithId);
      }
    });

    let newInput = displayValue;
    const sortedReplacements = Array.from(replacementMap.entries()).sort(
      (a, b) => b[0].length - a[0].length
    );

    sortedReplacements.forEach(([display, storage]) => {
      const escaped = display.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
      newInput = newInput.replace(new RegExp(escaped, "g"), storage);
    });

    setInput(newInput);
    handleMentionInputChange(e);
  };

  const sendMessage = async (e: React.FormEvent) => {
    e.preventDefault();
    if ((!input.trim() && selectedFiles.length === 0) || isLoading) return;

    const description =
      extractPlainText(input) || "Use the attached files to complete the task.";
    const selectedTaskPolicy = availableTaskPolicies.find(
      (policy) => policy.id === selectedTaskPolicyId
    );
    const body = {
      description,
      project_id: selectedProjectId,
      task_policy: buildTaskPolicyDocument(selectedTaskPolicy?.policy),
      parameters: {
        context: {
          project_id: selectedProjectId,
          task_policy_rule_id: selectedTaskPolicy?.id,
          task_policy_rule_name: selectedTaskPolicy?.name,
        },
        task_type: "chat",
        interaction: { channel: "web" },
        ...parameters,
        ...(agent.modelOverrideId
          ? { model_override: agent.modelOverrideId }
          : {}),
        session_id: `chat-${Date.now()}`,
        // Additive for this run only. The activity resolves these against
        // the agent's own tools and refuses the run if one has gone away,
        // so a stale pick fails loudly instead of silently running short.
        // Only id and name travel: the logo is for the chip, not the run.
        ...(taskConnections.length > 0
          ? { connections: taskConnections.map(toRunRef) }
          : {}),
        ...(taskSkills.length > 0 ? { skills: taskSkills.map(toRunRef) } : {}),
      },
    };

    setIsLoading(true);
    setComposerError(null);
    try {
      const uploaded = await uploadAttachments(selectedFiles);
      const attachments = uploaded.length > 0 ? { attachments: uploaded } : {};
      if (scheduledAt) {
        // Nothing runs until then, so the task page takes over.
        const result = await scheduleTask(agent.id, {
          ...body,
          ...attachments,
          scheduled_at: scheduledAt.toISOString(),
        });
        if (result.error || !result.data) {
          setComposerError(apiErrorMessage(result, t("errors.scheduleFailed")));
          return;
        }
        router.push(`/tasks/${result.data.id}`);
        return;
      }
      const result = await createTask(agent.id, { ...body, ...attachments });
      if (result.error || !result.data) {
        setComposerError(apiErrorMessage(result, t("errors.sendFailed")));
        return;
      }
      const created = result.data;
      setTask({
        id: created.id,
        agent_id: agent.id,
        agent_name: agent.name,
        description: created.description,
        status: created.status,
        created_at: created.created_at,
        created_by: created.created_by ?? user?.id ?? null,
      });
      onTaskCreated?.(created.id);
    } catch (error) {
      console.error("Failed to send message", error);
      setComposerError(`${t("errors.sendFailed")}: ${formatApiError(error)}`);
    } finally {
      setIsLoading(false);
    }
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (handleMentionKeyDown(e)) {
      return;
    }

    if (e.key === "Enter" && !e.shiftKey && !showMentions) {
      e.preventDefault();
      void sendMessage(e);
    }
  };

  if (task) {
    return (
      <div className={cn("flex h-full min-h-0 w-full flex-col", className)}>
        <TaskConversation task={task} withControls continuous={continuous} />
      </div>
    );
  }

  return (
    <div
      className={cn(
        "mx-auto flex h-full w-full flex-col rounded-lg",
        startCentered
          ? "max-w-3xl justify-center gap-8 overflow-y-auto overflow-x-hidden py-8 md:overflow-visible md:py-0"
          : "justify-between gap-0 overflow-hidden",
        className
      )}
    >
      {welcomeComponent || placeholder ? (
        <div
          className={cn(
            startCentered
              ? "flex w-full flex-none items-center justify-center"
              : "flex min-h-0 w-full flex-1 items-center justify-center pb-24"
          )}
        >
          {welcomeComponent ? (
            welcomeComponent
          ) : (
            <div className="relative flex flex-col items-center justify-center">
              <h1 className="relative z-10 text-link">{placeholder}</h1>
            </div>
          )}
        </div>
      ) : null}

      <div
        className={cn(
          "group relative mx-auto w-full",
          !embedded && "max-w-3xl px-4 md:px-6"
        )}
      >
        <div
          ref={cardContainerRef}
          className={cn("relative w-full cursor-auto", !embedded && "pb-3")}
        >
          {composerError && (
            <div className="mb-2">
              <FormError>{composerError}</FormError>
            </div>
          )}
          <ChatInputArea
            input={input}
            inputDisplay={inputDisplay}
            onInputChange={handleInputChange}
            onSubmit={sendMessage}
            isLoading={isLoading}
            placeholder={t("writeNewTaskFor", { agentName: agent.name })}
            selectedFiles={selectedFiles}
            onRemoveFile={removeFile}
            onOpenFileDialog={openFileDialog}
            onFileSelect={handleFileSelect}
            fileInputRef={fileInputRef}
            textareaRef={textareaRef}
            onKeyDown={handleKeyDown}
            mentionProps={{
              show: showMentions,
              agents: filteredAgents,
              position: mentionPosition,
              selectedIndex: selectedMentionIndex,
              menuRef: mentionMenuRef,
              onAgentSelect: handleAgentSelect,
            }}
            containerRef={cardContainerRef}
            variant="centered"
            rows={3}
            runNotice={
              offlineRunner ? t("runnerOffline", { name: offlineRunner }) : null
            }
            agentPicker={
              <AgentRunPicker
                agent={agent}
                agents={availableAgents}
                onAgentChange={onAgentChange}
                runOptions={runOptions}
                disabled={isLoading}
              />
            }
            currentProjectId={selectedProjectId}
            availableProjects={availableProjects}
            onProjectChange={setSelectedProjectId}
            currentTaskPolicyId={selectedTaskPolicyId}
            availableTaskPolicies={availableTaskPolicies}
            onTaskPolicyChange={setSelectedTaskPolicyId}
            taskConnections={taskConnections}
            taskSkills={taskSkills}
            onTaskConnectionsChange={setTaskConnections}
            onTaskSkillsChange={setTaskSkills}
            scheduledAt={scheduledAt}
            onScheduledAtChange={setScheduledAt}
          />
        </div>
      </div>

      {/* Starter chips. Their own boundary: they may still be loading while
          the composer above is already usable. */}
      {startCentered && badgeSuggestions && (
        <div className="w-full flex-none pb-4">
          <React.Suspense fallback={<BadgeSuggestionsSkeleton />}>
            <BadgeSuggestions
              suggestions={badgeSuggestions}
              onBadgeClick={handleBadgeClick}
              visible
            />
          </React.Suspense>
        </div>
      )}
    </div>
  );
}
