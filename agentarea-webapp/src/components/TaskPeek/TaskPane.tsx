"use client";

import type { ReactNode } from "react";
import { useFormatter, useLocale, useNow, useTranslations } from "next-intl";
import { ChevronRight, Clock, ExternalLink, Wallet, X } from "lucide-react";
import { AgentAvatar } from "@/components/AgentAvatar";
import type { ApprovalDecisionResult } from "@/components/Approvals/ApprovalDecisionCard";
import {
  TaskConversation,
  type TaskConversationActivity,
} from "@/components/Chat/TaskConversation";
import { extractTaskResult } from "@/components/Chat/taskResult";
import {
  fmtCost,
  formatRelative,
  isPending,
} from "@/components/Inbox/inboxShared";
import { TaskStatus } from "@/components/TaskStatus";
import { Button } from "@/components/ui/button";
import { StatusIndicator } from "@/components/ui/status-indicator";
import Link from "@/components/WorkspaceLink";
import { useCurrency } from "@/hooks/useCurrency";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import type { TaskWithAgent } from "@/lib/api";

/**
 * A task read beside a list: who does it, its state and cost, then the same
 * transcript and composer as its page. The inbox's reading pane and the panel
 * any page opens a task in are both this.
 */
export function TaskPane({
  task,
  status,
  crumb,
  actions,
  withControls = false,
  onClose,
  onDecideApproval,
  onActivityChange,
}: {
  task: TaskWithAgent;
  /** The state to show, when the host knows a newer one than the task's. */
  status?: string;
  /** After the agent's name: what the pane is for. */
  crumb?: string;
  /** Header actions before "open". */
  actions?: ReactNode;
  /** Stop on the send button while the agent works. */
  withControls?: boolean;
  onClose: () => void;
  onDecideApproval?: (
    escalationId: string,
    approved: boolean,
    comment: string
  ) => Promise<ApprovalDecisionResult>;
  onActivityChange?: (activity: TaskConversationActivity) => void;
}) {
  const router = useWorkspaceRouter();
  const t = useTranslations("InboxPage");
  const format = useFormatter();
  const now = useNow({ updateInterval: 60_000 });
  const locale = useLocale();
  const { currency } = useCurrency();

  const shownStatus = status ?? task.status;
  const agentName = task.agent_name || t("row.unknownAgent");
  const hasResult = extractTaskResult(task.result).kind !== "empty";
  const failureText = task.error || task.failure_reason;
  const failureKind = shownStatus === "blocked" ? "attention" : "failed";

  // Shown only when the transcript carries no assistant answer of its own,
  // under the task's recorded result the conversation sets there itself.
  const resultFallback = (
    <>
      {!hasResult && failureText && (
        <StatusIndicator
          kind={failureKind}
          size="sm"
          className="max-w-3xl whitespace-pre-wrap break-words text-body [overflow-wrap:anywhere]"
        >
          {failureText}
        </StatusIndicator>
      )}
      {!hasResult && !failureText && (
        <p className="text-body text-muted-foreground">
          {isPending(shownStatus)
            ? t("detail.outputPending")
            : t("detail.noOutput")}
        </p>
      )}
      {hasResult && failureText && (
        <StatusIndicator
          kind={failureKind}
          size="sm"
          className="mt-4 break-words text-body [overflow-wrap:anywhere]"
        >
          {failureText}
        </StatusIndicator>
      )}
    </>
  );

  return (
    <div className="flex h-full min-h-0 flex-1 flex-col bg-background">
      <header className="shrink-0 border-b border-border px-5 py-3 sm:px-6">
        <div className="flex items-center justify-between gap-3">
          <div className="flex min-w-0 items-center gap-2 text-caption text-muted-foreground">
            <AgentAvatar
              agent={{ id: task.agent_id || agentName, name: agentName }}
              size="xs"
            />
            <span className="truncate font-medium text-muted-foreground">
              {agentName}
            </span>
            {crumb && (
              <>
                <ChevronRight size={13} aria-hidden />
                <span className="shrink-0">{crumb}</span>
              </>
            )}
          </div>
          <div className="flex shrink-0 items-center gap-1">
            {actions}
            <Link
              href={`/tasks/${task.id}`}
              className="inline-flex h-7 items-center gap-1 rounded-md px-2 text-caption font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <ExternalLink size={12} aria-hidden />
              <span className="max-sm:sr-only">{t("detail.openChat")}</span>
            </Link>
            <Button
              type="button"
              variant="ghost"
              size="xs"
              onClick={onClose}
              aria-label={t("detail.close")}
              className="h-7 w-7 p-0"
            >
              <X size={14} strokeWidth={2} />
            </Button>
          </div>
        </div>

        {/* The request itself opens the transcript as a user message, exactly
            as in the chat, so the header does not repeat it. */}
        <div className="mt-3 flex flex-wrap items-center gap-2 text-caption">
          <span className="inline-flex items-center rounded-full border border-border bg-muted/40 px-2.5 py-1">
            <TaskStatus status={shownStatus} />
          </span>
          <span className="inline-flex items-center gap-1.5 rounded-full border border-border px-2.5 py-1 text-muted-foreground">
            <Clock size={13} aria-hidden />
            <span>
              {formatRelative(format, now, task.created_at) ||
                t("detail.requestedRecently")}
            </span>
          </span>
          <span className="inline-flex items-center gap-1.5 rounded-full border border-border px-2.5 py-1 font-mono text-muted-foreground">
            <Wallet size={13} aria-hidden />
            <span>{fmtCost(task.total_cost, currency, locale)}</span>
          </span>
        </div>
      </header>

      {/* Keyed so switching tasks resets the event stream instead of folding
          two tasks into one conversation. */}
      <div className="min-h-0 flex-1">
        <TaskConversation
          key={String(task.id)}
          task={{
            id: String(task.id),
            agent_id: task.agent_id,
            description: task.description,
            agent_name: task.agent_name,
            status: shownStatus,
            created_at: task.created_at,
            created_by: task.created_by ?? null,
            result: task.result,
          }}
          currentStatus={shownStatus}
          fallback={resultFallback}
          withControls={withControls}
          onActivityChange={onActivityChange}
          onRefresh={() => router.refresh()}
          onDecideApproval={onDecideApproval}
        />
      </div>
    </div>
  );
}
