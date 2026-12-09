"use client";

import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  useTransition,
  type ReactNode,
} from "react";
import { useTranslations } from "next-intl";
import { Check } from "lucide-react";
import { parseAsString, parseAsStringLiteral, useQueryState } from "nuqs";
import type { ApprovalDecisionResult } from "@/components/Approvals/ApprovalDecisionCard";
import ContentBlock from "@/components/ContentBlock/ContentBlock";
import RetryEmptyState from "@/components/EmptyState/RetryEmptyState";
import FormError from "@/components/FormError";
import { InboxBatchDecisionDialog } from "@/components/Inbox/InboxBatchDecisionDialog";
import { InboxClientPanel } from "@/components/Inbox/InboxClientPanel";
import { InboxDecisionList } from "@/components/Inbox/InboxDecisionList";
import { InboxDetailEmpty } from "@/components/Inbox/InboxDetailEmpty";
import { InboxEmptyState } from "@/components/Inbox/InboxEmptyState";
import { InboxSelectionBar } from "@/components/Inbox/InboxSelectionBar";
import {
  countInbox,
  decidedStatus,
  FILTER_KEYS,
  inboxBucket,
  isPending,
  pruneDecided,
  type DecidedEscalations,
  type FilterValue,
  type InboxDecision,
  type InboxTask,
  type InboxToolCall,
} from "@/components/Inbox/inboxShared";
import { InboxTaskList } from "@/components/Inbox/InboxTaskList";
import { InboxToolbar } from "@/components/Inbox/InboxToolbar";
import { InboxToolCallList } from "@/components/Inbox/InboxToolCallList";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import {
  useWorkspaceRouter,
  WorkspaceScope,
} from "@/hooks/useWorkspaceNavigation";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { resolveEscalationAction } from "@/lib/server-actions";
import {
  ALL_WORKSPACES_TARGET_PARAM,
  workspacePath,
} from "@/lib/workspace-routes";

interface InboxClientProps {
  items: InboxTask[];
  error: string | null;
  decisions: InboxDecision[];
  decisionsTotal: number;
  decisionsError: string | null;
  /** Client tool calls waiting on an approval link. */
  toolCalls: InboxToolCall[];
  toolCallsError: string | null;
  /** The page's trail; the inbox's own title when omitted. */
  breadcrumb?: { label: string; href?: string }[];
  /**
   * Items from many workspaces, each carrying its own: each row and the open
   * pane act in theirs, and the URL names the open one's for its actions. No
   * decisions tab: decisions are listed per workspace.
   */
  allWorkspaces?: boolean;
}

type BatchDecision = { approved: boolean; tasks: InboxTask[] };

export function InboxClient({
  items,
  error,
  decisions,
  decisionsTotal,
  decisionsError,
  toolCalls,
  toolCallsError,
  breadcrumb,
  allWorkspaces = false,
}: InboxClientProps) {
  const router = useWorkspaceRouter();
  const t = useTranslations("InboxPage");
  const [filter, setFilter] = useQueryState(
    "filter",
    parseAsStringLiteral(FILTER_KEYS).withDefault("all")
  );
  const [, setOpenWorkspace] = useQueryState(
    ALL_WORKSPACES_TARGET_PARAM,
    parseAsString
  );
  // A path in the item's own workspace, or in the page's.
  const pathOf = (item: { workspace?: { slug: string } }, path: string) =>
    item.workspace ? workspacePath(item.workspace.slug, path) : path;
  const [isCompactLayout, setIsCompactLayout] = useState(false);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [checked, setChecked] = useState<Set<string>>(new Set());
  const [resolved, setResolved] = useState<DecidedEscalations>({});
  const [resolveError, setResolveError] = useState<string | null>(null);
  const [batch, setBatch] = useState<BatchDecision | null>(null);
  const [, startTransition] = useTransition();

  useEffect(() => {
    setResolved((prev) => pruneDecided(prev, items));
    setChecked(new Set());
  }, [items]);

  useEffect(() => {
    const mql = window.matchMedia("(max-width: 1023px)");
    const onChange = () => setIsCompactLayout(mql.matches);
    onChange();
    mql.addEventListener("change", onChange);
    return () => mql.removeEventListener("change", onChange);
  }, []);

  const effectiveStatus = useCallback(
    (task: InboxTask): string => decidedStatus(task, resolved),
    [resolved]
  );

  const { counts, unknown } = useMemo(
    () =>
      countInbox(items.map(effectiveStatus), decisionsTotal, toolCalls.length),
    [items, effectiveStatus, decisionsTotal, toolCalls.length]
  );

  useEffect(() => {
    if (unknown.length > 0) {
      console.error("Inbox returned statuses it has no filter for", unknown);
    }
  }, [unknown]);

  const showingDecisions = filter === "decided";
  const showingToolCalls =
    (filter === "all" || filter === "pending") && toolCalls.length > 0;
  const visible = useMemo(() => {
    if (filter === "decided") return [];
    return items.filter((task) =>
      filter === "all" ? true : inboxBucket(effectiveStatus(task)) === filter
    );
  }, [items, filter, effectiveStatus]);

  // Nothing to list: no split at all, the empty state takes the whole page.
  // A failed decisions load is not empty — its retry shows in the list.
  const listEmpty = showingDecisions
    ? !decisionsError && decisions.length === 0
    : visible.length === 0 && !showingToolCalls;

  const selected =
    visible.find((task) => String(task.id) === selectedId) ?? null;

  // The open item's workspace is in the URL: the actions its pane posts go to
  // the page URL, and the proxy scopes them by it.
  const openSlug = allWorkspaces ? (selected?.workspace?.slug ?? null) : null;
  useEffect(() => {
    if (allWorkspaces) void setOpenWorkspace(openSlug);
  }, [allWorkspaces, openSlug, setOpenWorkspace]);
  // Keep the reading surface in sync with an optimistic resolve so the action
  // footer never offers controls for a task that has already been handled.
  const selectedWithEffectiveStatus = selected
    ? { ...selected, status: effectiveStatus(selected) }
    : null;
  const decidable = (task: InboxTask) =>
    isPending(effectiveStatus(task)) && Boolean(task.escalation_id);
  const pendingTasks = items.filter(decidable);
  const anyChecked = checked.size > 0;

  function changeFilter(next: FilterValue) {
    setFilter(next);
    setChecked(new Set());
    setSelectedId(null);
  }

  // Jump to the first task still waiting on a decision; a filter that hides
  // it (input / blocked / decided) switches to the approval queue first.
  // A held tool call is decided on its own page, so it is next only when no
  // task is waiting.
  function openNextPending() {
    const next = items.find((task) => isPending(effectiveStatus(task)));
    if (!next) {
      if (toolCalls[0]) {
        router.push(pathOf(toolCalls[0], `/approve/${toolCalls[0].id}`));
      }
      return;
    }
    if (filter !== "all" && filter !== "pending") changeFilter("pending");
    setSelectedId(String(next.id));
  }

  function toggleCheck(id: string) {
    setChecked((prev) => {
      const next = new Set(prev);
      next.has(id) ? next.delete(id) : next.add(id);
      return next;
    });
  }

  async function resolveOne(
    task: InboxTask,
    approved: boolean,
    comment = "",
    escalationId = task.escalation_id
  ): Promise<ApprovalDecisionResult> {
    const id = String(task.id);

    if (!escalationId) {
      router.push(pathOf(task, `/tasks/${id}`));
      return;
    }

    if (selectedId === id) {
      const next = visible.find(
        (item) => String(item.id) !== id && decidable(item)
      );
      setSelectedId(next ? String(next.id) : null);
    }

    setResolved((prev) => ({ ...prev, [id]: escalationId }));
    setChecked((prev) => {
      const next = new Set(prev);
      next.delete(id);
      return next;
    });
    setResolveError(null);

    const label = t("resolveFailed", {
      task: task.description || t("row.untitled"),
    });
    const revert = () =>
      setResolved((prev) => {
        const next = { ...prev };
        delete next[id];
        return next;
      });

    try {
      const result = await resolveEscalationAction(
        task.agent_id,
        id,
        escalationId,
        approved,
        comment,
        task.workspace?.slug
      );
      if (result.error) {
        console.error("Failed to resolve escalation:", result.error);
        revert();
        setResolveError(apiErrorMessage(result, label));
        return result;
      }
      startTransition(() => router.refresh());
      return result;
    } catch (e) {
      console.error("Failed to resolve escalation:", e);
      revert();
      setResolveError(`${label}: ${formatApiError(e)}`);
      return { error: e };
    }
  }

  async function resolveMany(
    tasks: InboxTask[],
    approved: boolean,
    comment: string
  ) {
    const targets = tasks.filter(decidable);
    if (!targets.length) return;

    setResolved((prev) => {
      const next = { ...prev };
      for (const task of targets) {
        next[String(task.id)] = task.escalation_id as string;
      }
      return next;
    });
    setChecked(new Set());
    setSelectedId(null);
    setResolveError(null);

    const outcomes = await Promise.allSettled(
      targets.map((task) =>
        resolveEscalationAction(
          task.agent_id,
          String(task.id),
          task.escalation_id as string,
          approved,
          comment,
          task.workspace?.slug
        )
      )
    );
    const failures: { task: InboxTask; reason: string }[] = [];
    outcomes.forEach((outcome, index) => {
      const task = targets[index];
      if (outcome.status === "rejected") {
        failures.push({ task, reason: formatApiError(outcome.reason) });
      } else if (outcome.value.error) {
        failures.push({ task, reason: formatApiError(outcome.value.error) });
      }
    });

    if (failures.length > 0) {
      console.error("Failed to resolve escalations:", failures);
      setResolved((prev) => {
        const next = { ...prev };
        for (const { task } of failures) delete next[String(task.id)];
        return next;
      });
      setResolveError(
        `${t("resolveManyFailed", {
          failed: failures.length,
          total: targets.length,
        })}: ${failures
          .map(
            ({ task, reason }) =>
              `${task.description || t("row.untitled")} (${reason})`
          )
          .join(", ")}`
      );
    }
    startTransition(() => router.refresh());
  }

  // Deciding several at once always shows each call first: the batch dialog
  // lists every tool and its arguments before anything is sent.
  function confirmBatch(tasks: InboxTask[], approved: boolean) {
    const targets = tasks.filter(decidable);
    if (targets.length) setBatch({ approved, tasks: targets });
  }

  const checkedTasks = items.filter((task) => checked.has(String(task.id)));

  const approveAll =
    filter === "pending" && pendingTasks.length > 0 ? (
      <Button
        size="xs"
        className="shrink-0"
        onClick={() => confirmBatch(pendingTasks, true)}
      >
        <Check />
        {t("approveAll")}
      </Button>
    ) : null;

  return (
    <ContentBlock
      header={{
        breadcrumb: breadcrumb ?? [{ label: t("title") }],
        controls: approveAll,
      }}
      subheader={
        error ? undefined : (
          <InboxToolbar
            counts={counts}
            filter={filter}
            onChange={changeFilter}
            filters={
              allWorkspaces
                ? FILTER_KEYS.filter((key) => key !== "decided")
                : FILTER_KEYS
            }
          />
        )
      }
      className="flex min-h-0 flex-1 flex-col overflow-hidden p-0"
    >
      {error ? (
        <RetryEmptyState title={t("loadFailed")} description={error} />
      ) : listEmpty ? (
        <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">
          {resolveError && (
            <FormError className="m-3 mb-0">{resolveError}</FormError>
          )}
          {toolCallsError && (
            <FormError className="m-3 mb-0">{toolCallsError}</FormError>
          )}
          <InboxEmptyState filter={filter} counts={counts} />
        </div>
      ) : (
        <div className="flex min-h-0 flex-1 overflow-hidden">
          <Sheet
            open={isCompactLayout && Boolean(selected)}
            onOpenChange={(open) => {
              if (!open) setSelectedId(null);
            }}
          >
            <SheetContent
              side="right"
              // Full width inside the page frame (8px each side) on tablets.
              className="flex h-full w-full max-w-none flex-col p-0 sm:w-[calc(100%-1rem)] sm:max-w-none lg:hidden [&>button]:hidden"
            >
              <SheetHeader className="sr-only">
                <SheetTitle>{t("sheet.title")}</SheetTitle>
                <SheetDescription>{t("sheet.description")}</SheetDescription>
              </SheetHeader>
              <OpenPane task={selectedWithEffectiveStatus}>
                <InboxClientPanel
                  task={selectedWithEffectiveStatus}
                  onResolve={resolveOne}
                  onClose={() => setSelectedId(null)}
                />
              </OpenPane>
            </SheetContent>
          </Sheet>

          <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden lg:w-[40%] lg:min-w-[360px] lg:max-w-[520px] lg:flex-none lg:border-r lg:border-border">
            {anyChecked && (
              <InboxSelectionBar
                checkedCount={checked.size}
                onApprove={() => confirmBatch(checkedTasks, true)}
                onReject={() => confirmBatch(checkedTasks, false)}
                onClear={() => setChecked(new Set())}
              />
            )}

            {resolveError && (
              <FormError className="m-3 mb-0">{resolveError}</FormError>
            )}
            {toolCallsError && (
              <FormError className="m-3 mb-0">{toolCallsError}</FormError>
            )}

            <div className="min-h-0 flex-1 overflow-y-auto">
              {showingDecisions ? (
                <InboxDecisionList
                  decisions={decisions}
                  error={decisionsError}
                />
              ) : (
                <>
                  {showingToolCalls && (
                    <InboxToolCallList approvals={toolCalls} />
                  )}
                  {visible.length > 0 && (
                    <InboxTaskList
                      visible={visible}
                      selectedId={selectedId}
                      checked={checked}
                      anyChecked={anyChecked}
                      effectiveStatus={effectiveStatus}
                      onSelect={setSelectedId}
                      onToggleCheck={toggleCheck}
                      onResolve={(task, approved) => {
                        void resolveOne(task, approved);
                      }}
                    />
                  )}
                </>
              )}
            </div>
          </div>

          {!isCompactLayout && (
            <aside className="hidden min-h-0 min-w-0 flex-1 overflow-hidden bg-background lg:flex">
              {selectedWithEffectiveStatus ? (
                <OpenPane task={selectedWithEffectiveStatus}>
                  <InboxClientPanel
                    task={selectedWithEffectiveStatus}
                    onResolve={resolveOne}
                    onClose={() => setSelectedId(null)}
                  />
                </OpenPane>
              ) : (
                <InboxDetailEmpty
                  pendingCount={counts.pending}
                  onOpenNextPending={openNextPending}
                />
              )}
            </aside>
          )}
        </div>
      )}

      <InboxBatchDecisionDialog
        approved={batch?.approved ?? null}
        tasks={batch?.tasks ?? []}
        onCancel={() => setBatch(null)}
        onConfirm={(approved, comment) => {
          const tasks = batch?.tasks ?? [];
          setBatch(null);
          void resolveMany(tasks, approved, comment);
        }}
      />
    </ContentBlock>
  );
}

/** The open item's pane, in the item's own workspace when it carries one. */
function OpenPane({
  task,
  children,
}: {
  task: InboxTask | null;
  children: ReactNode;
}) {
  return task?.workspace ? (
    <WorkspaceScope slug={task.workspace.slug}>{children}</WorkspaceScope>
  ) : (
    <>{children}</>
  );
}
