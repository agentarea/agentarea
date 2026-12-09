import type { useFormatter } from "next-intl";
import type { GetInboxItemsV1InboxGetData } from "@/api/client";
import type {
  ApprovalDecision,
  ToolCallApprovalResponse,
} from "@/api/client/types.gen";
import type { TaskWithAgent } from "@/lib/api";
import { formatMoney } from "@/lib/money";
import { parseUtcTimestamp } from "@/utils/dateUtils";

export const FILTER_KEYS = [
  "all",
  "pending",
  "input",
  "blocked",
  "decided",
] as const;
export type FilterValue = (typeof FILTER_KEYS)[number];
export type InboxCounts = Record<FilterValue, number>;
/** The workspace an item of the all-workspaces inbox belongs to. */
export type InboxWorkspace = { slug: string; name: string };

export type InboxTask = TaskWithAgent & {
  total_cost?: number | null;
  /** Set on the all-workspaces inbox, where items come from many. */
  workspace?: InboxWorkspace;
};

/** A client tool call waiting on its approval link. */
export type InboxToolCall = ToolCallApprovalResponse & {
  /** Set on the all-workspaces inbox, where items come from many. */
  workspace?: InboxWorkspace;
};
/** A recorded approval decision with its decider resolved to a name. */
export type InboxDecision = ApprovalDecision & {
  decided_by_name: string | null;
};

type InboxStatus = NonNullable<
  NonNullable<GetInboxItemsV1InboxGetData["query"]>["status"]
>;
/** Task-status buckets; "decided" lists approval decisions, not tasks. */
type InboxBucket = Exclude<FilterValue, "all" | "decided">;

const BUCKET_BY_STATUS: Record<InboxStatus, InboxBucket> = {
  waiting_for_approval: "pending",
  waiting_for_input: "input",
  blocked: "blocked",
};

/** Approving or rejecting an escalation resumes the task, which leaves the inbox. */
export const RESOLVED_ESCALATION_STATUS = "running";

export function inboxBucket(status: string): InboxBucket | null {
  return Object.hasOwn(BUCKET_BY_STATUS, status)
    ? BUCKET_BY_STATUS[status as InboxStatus]
    : null;
}

const ROW_PREVIEW = {
  pending: "row.waiting",
  input: "row.needsInput",
  blocked: "row.blocked",
} as const satisfies Record<InboxBucket, string>;

/**
 * What a row says it is waiting for. A blocked run names the prerequisite it
 * hit; an escalation just decided here reads as moving on until it reloads.
 */
export function inboxRowPreview(
  status: string,
  reason?: string | null
):
  | { text: string }
  | { key: (typeof ROW_PREVIEW)[InboxBucket] | "row.resuming" } {
  const bucket = inboxBucket(status);
  if (bucket === "blocked" && reason?.trim()) return { text: reason.trim() };
  return { key: bucket ? ROW_PREVIEW[bucket] : "row.resuming" };
}

export function isPending(status: string): boolean {
  return inboxBucket(status) === "pending";
}

/** Task id -> the escalation the user decided on this page. */
export type DecidedEscalations = Record<string, string>;

/**
 * The status to show for a task. A decision is shown as made until the server
 * stops listing that approval as pending: the inbox reloads before the
 * workflow has written the task's new status, and once the decision lands the
 * workflow no longer reports the escalation it settled. A new escalation on
 * the same task is pending again.
 */
export function decidedStatus(
  task: Pick<InboxTask, "id" | "status" | "escalation_id">,
  decided: DecidedEscalations
): string {
  const escalationId = decided[String(task.id)];
  if (escalationId === undefined || !isPending(task.status)) return task.status;
  return !task.escalation_id || task.escalation_id === escalationId
    ? RESOLVED_ESCALATION_STATUS
    : task.status;
}

/** Keep only the decisions the reloaded items have not caught up with yet. */
export function pruneDecided(
  decided: DecidedEscalations,
  items: Pick<InboxTask, "id" | "status" | "escalation_id">[]
): DecidedEscalations {
  const next: DecidedEscalations = {};
  for (const task of items) {
    const id = String(task.id);
    if (
      decided[id] !== undefined &&
      decidedStatus(task, decided) === RESOLVED_ESCALATION_STATUS
    ) {
      next[id] = decided[id];
    }
  }
  return next;
}

/**
 * Counts per filter, plus the statuses no filter can hold. `decided` is the
 * number of recorded approval decisions; those are not tasks, so `all` leaves
 * them out. `heldToolCalls` are client tool calls waiting on an approval link:
 * they wait on a person like a task does, so `all` and `pending` count them.
 */
export function countInbox(
  statuses: string[],
  decided = 0,
  heldToolCalls = 0
): {
  counts: InboxCounts;
  unknown: string[];
} {
  const counts: InboxCounts = {
    all: statuses.length + heldToolCalls,
    pending: heldToolCalls,
    input: 0,
    blocked: 0,
    decided,
  };
  const unknown: string[] = [];
  for (const status of statuses) {
    const bucket = inboxBucket(status);
    if (bucket) counts[bucket]++;
    else if (status !== RESOLVED_ESCALATION_STATUS) unknown.push(status);
  }
  return { counts, unknown };
}

/**
 * "2 days ago" in the active locale. Pass next-intl's `useFormatter()` and
 * `useNow()`: an explicit `now` keeps server and client markup in step.
 */
export function formatRelative(
  format: Pick<ReturnType<typeof useFormatter>, "relativeTime">,
  now: Date,
  dateStr?: string | null
): string {
  const date = parseUtcTimestamp(dateStr);
  return date ? format.relativeTime(date, now) : "";
}

export function fmtCost(
  cost?: number | null,
  currency: string | null = null,
  locale: string = "en"
): string {
  return cost == null ? "—" : formatMoney(Number(cost), currency, locale);
}
