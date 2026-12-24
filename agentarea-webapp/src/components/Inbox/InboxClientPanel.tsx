"use client";

import { useTranslations } from "next-intl";
import type { ApprovalDecisionResult } from "@/components/Approvals/ApprovalDecisionCard";
import { InboxDoneButton } from "@/components/Inbox/InboxDoneButton";
import type { InboxTask } from "@/components/Inbox/inboxShared";
import { TaskPane } from "@/components/TaskPeek/TaskPane";

interface InboxClientPanelProps {
  task: InboxTask | null;
  onResolve: (
    task: InboxTask,
    approved: boolean,
    comment: string,
    escalationId: string
  ) => Promise<ApprovalDecisionResult>;
  onClose: () => void;
  /** Takes a blocked task off the inbox. */
  onDismiss: (task: InboxTask) => void;
}

export function InboxClientPanel({
  task,
  onResolve,
  onClose,
  onDismiss,
}: InboxClientPanelProps) {
  const t = useTranslations("InboxPage");

  // The empty reading pane is InboxDetailEmpty; a null task only reaches here
  // while the mobile sheet slides shut.
  if (!task) return null;

  return (
    <TaskPane
      task={task}
      crumb={t("detail.review")}
      actions={
        task.status === "blocked" && (
          <InboxDoneButton onClick={() => onDismiss(task)} />
        )
      }
      onClose={onClose}
      onDecideApproval={(escalationId, approved, comment) =>
        onResolve(task, approved, comment, escalationId)
      }
    />
  );
}
