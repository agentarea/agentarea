/**
 * Every status in the app is drawn as one of these kinds. A kind fixes the
 * glyph and its colour (see `StatusIndicator`); the presentation helpers below
 * only pick a kind and a label, so no call site can pair an icon with a colour
 * of its own.
 */
export type StatusKind =
  /** Not set up, never attempted, or a value we don't recognise. */
  | "draft"
  /** Accepted, not started yet. */
  | "queued"
  /** Waiting for its moment. */
  | "scheduled"
  /** In flight: executing, starting, verifying. */
  | "running"
  /** Waiting on a person: input, approval, an unblock, a renewal. */
  | "attention"
  | "paused"
  /** Switched on and healthy. */
  | "active"
  /** Switched off or stopped. */
  | "off"
  /** Finished successfully. */
  | "done"
  | "failed"
  /** Ended by someone: cancelled, revoked, refunded, expired. */
  | "cancelled";

const MUTED = "hsl(var(--muted-foreground))";

/** The kinds as CSS colours, for what a Tailwind class can't reach — chart
 * strokes, inline marker styles. Matches `StatusIndicator`. */
export const STATUS_KIND_COLOR: Record<StatusKind, string> = {
  draft: MUTED,
  queued: MUTED,
  scheduled: MUTED,
  running: "hsl(var(--status-info))",
  attention: "hsl(var(--status-attention))",
  paused: MUTED,
  active: "hsl(var(--status-success))",
  off: MUTED,
  done: "hsl(var(--status-info))",
  failed: "hsl(var(--status-danger))",
  cancelled: MUTED,
};

export type StatusIndicatorSize = "default" | "sm";

export type StatusPresentation = {
  label: string;
  labelKey?: string;
  kind: StatusKind;
};

export function normalizeStatus(status: string): string {
  return status.trim().toLowerCase();
}

function fallbackStatusPresentation(status: string): StatusPresentation {
  return { label: status, kind: "draft" };
}

/** A client's runner is online while its socket to the platform is connected. */
export function getRunnerStatusPresentation(
  online: boolean
): StatusPresentation {
  return online
    ? { label: "Online", labelKey: "online", kind: "active" }
    : { label: "Offline", labelKey: "offline", kind: "off" };
}

export function getMcpVerificationStatusPresentation(
  status: string
): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "succeeded":
      return { label: "Verified", labelKey: "connected", kind: "active" };
    case "in_progress":
      return { label: "Verifying", labelKey: "starting", kind: "running" };
    case "failed":
      return { label: "Failed", labelKey: "error", kind: "failed" };
    case "never_attempted":
      return { label: "Not verified", labelKey: "setup", kind: "draft" };
    default:
      return fallbackStatusPresentation(status);
  }
}

export function getMcpHealthStatusPresentation(
  status: string
): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "connected":
      return { label: "Connected", labelKey: "connected", kind: "active" };
    case "healthy":
      return { label: "Healthy", kind: "active" };
    // A server that runs is up — steady state, not work in flight.
    case "running":
      return { label: "Running", labelKey: "running", kind: "active" };
    case "starting":
    case "pending":
    case "in_progress":
      return { label: "Starting", labelKey: "starting", kind: "running" };
    case "setup":
    case "unknown":
      return { label: "Setup", labelKey: "setup", kind: "draft" };
    case "unhealthy":
      return { label: "Unhealthy", labelKey: "error", kind: "failed" };
    case "error":
      return { label: "Error", labelKey: "error", kind: "failed" };
    case "failed":
      return { label: "Failed", labelKey: "error", kind: "failed" };
    default:
      return fallbackStatusPresentation(status);
  }
}

export function getOpenApiConnectionStatusPresentation(
  status: string
): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "active":
      return { label: "Active", kind: "active" };
    case "connected":
      return { label: "Connected", kind: "active" };
    case "succeeded":
      return { label: "Succeeded", kind: "active" };
    case "running":
      return { label: "Running", kind: "running" };
    case "starting":
      return { label: "Starting", kind: "running" };
    case "pending":
      return { label: "Pending", kind: "queued" };
    case "failed":
      return { label: "Failed", kind: "failed" };
    case "error":
      return { label: "Error", kind: "failed" };
    default:
      return fallbackStatusPresentation(status);
  }
}

export function getOpenApiConnectionDisplayStatus(
  status: string,
  toolCount: number
): string {
  const normalized = normalizeStatus(status);

  if (
    normalized === "connected" ||
    normalized === "running" ||
    normalized === "succeeded" ||
    toolCount > 0
  ) {
    return "connected";
  }

  if (normalized === "pending" || normalized === "starting") {
    return "starting";
  }

  if (normalized === "failed") {
    return "failed";
  }

  return normalized;
}

export function getTaskStatusPresentation(status: string): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "completed":
      return { label: "Completed", labelKey: "completed", kind: "done" };
    case "success":
      return { label: "Success", labelKey: "success", kind: "done" };
    case "running":
    // A2A's name for the same state.
    case "working":
    case "in_progress":
      return { label: "Running", labelKey: "running", kind: "running" };
    // Everything that waits on a person — an answer, an approval, a turn-limit
    // continuation, or lifting a budget/policy block — reads as one status;
    // the task itself says which.
    case "input_required":
    case "waiting_for_input":
    case "waiting_for_approval":
    case "waiting_for_continuation":
    case "blocked":
      return {
        label: "Needs action",
        labelKey: "needsAction",
        kind: "attention",
      };
    case "failed":
      return { label: "Failed", labelKey: "failed", kind: "failed" };
    case "error":
      return { label: "Error", labelKey: "error", kind: "failed" };
    case "cancelled":
    case "canceled":
      return { label: "Cancelled", labelKey: "cancelled", kind: "cancelled" };
    case "paused":
      return { label: "Paused", labelKey: "paused", kind: "paused" };
    // Held by the platform, not a person: the run retries until the service answers.
    case "waiting_for_infrastructure":
      return {
        label: "Waiting for a service",
        labelKey: "waitingForInfrastructure",
        kind: "paused",
      };
    // Accepted but not picked up by a worker yet. `submitted` is the status a
    // task is created with and `preparing` precedes its dispatch; A2A folds
    // both into SUBMITTED alongside `pending`, and so do we.
    case "pending":
    case "submitted":
    case "preparing":
      return { label: "Pending", labelKey: "pending", kind: "queued" };
    case "scheduled":
      return { label: "Scheduled", labelKey: "scheduled", kind: "scheduled" };
    default:
      return fallbackStatusPresentation(status);
  }
}

/** What a bundle's deploy plan does with one of its entities. */
export function getBundleEntityStatusPresentation(
  status: string
): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "will_create":
      return {
        label: "Will be created",
        labelKey: "will_create",
        kind: "queued",
      };
    case "will_update":
      return {
        label: "Will be updated",
        labelKey: "will_update",
        kind: "attention",
      };
    case "unchanged":
      return { label: "Unchanged", labelKey: "unchanged", kind: "done" };
    case "already_exists":
      return {
        label: "Already here",
        labelKey: "already_exists",
        kind: "active",
      };
    case "orphaned":
      return { label: "Kept, not deleted", labelKey: "orphaned", kind: "off" };
    case "changes_not_applied":
      return {
        label: "Changes not applied",
        labelKey: "changes_not_applied",
        kind: "paused",
      };
    case "unsupported":
      return {
        label: "Unsupported",
        labelKey: "unsupported",
        kind: "cancelled",
      };
    default:
      return fallbackStatusPresentation(status);
  }
}

export function getApiKeyStatusPresentation(
  status: string
): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "active":
      return { label: "Active", kind: "active" };
    case "expired":
      return { label: "Expired", kind: "off" };
    case "revoked":
      return { label: "Revoked", kind: "cancelled" };
    default:
      return fallbackStatusPresentation(status);
  }
}

export function getTriggerStatusPresentation(
  status: string
): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "active":
      return { label: "Active", labelKey: "active", kind: "active" };
    case "inactive":
    case "disabled":
      return { label: "Inactive", labelKey: "inactive", kind: "off" };
    case "paused":
      return { label: "Paused", labelKey: "paused", kind: "paused" };
    case "error":
    case "failed":
      return { label: "Error", labelKey: "error", kind: "failed" };
    case "needs_owner":
      return {
        label: "Needs a new owner",
        labelKey: "needs_owner",
        kind: "attention",
      };
    default:
      return fallbackStatusPresentation(status);
  }
}

/** Why the dashboard lists a trigger as broken. A stopped trigger reads as off,
 * as it does in the trigger list. */
export function getBrokenTriggerStatusPresentation(
  reason: string
): StatusPresentation {
  switch (normalizeStatus(reason)) {
    case "failing":
      return { label: "Failing", kind: "failed" };
    case "stopped_after_failures":
      return { label: "Stopped after failures", kind: "off" };
    case "needs_owner":
      return { label: "Needs a new owner", kind: "attention" };
    default:
      return fallbackStatusPresentation(reason);
  }
}

/** Why the dashboard lists a connection as broken. */
export function getBrokenConnectionStatusPresentation(
  reason: string
): StatusPresentation {
  switch (normalizeStatus(reason)) {
    case "verification_failed":
      return { label: "Verification failed", kind: "failed" };
    case "last_call_failed":
      return { label: "Last call failed", kind: "failed" };
    default:
      return fallbackStatusPresentation(reason);
  }
}

/**
 * A stream subscriber's verdict on one event, or none at all. A verdict this
 * build does not know reads as "unknown" and asks for a look, never as a
 * neutral state.
 */
export function getStreamOutcomeStatusPresentation(
  verdict: string
): StatusPresentation {
  switch (normalizeStatus(verdict)) {
    case "reacted":
      return { label: "Reacted", labelKey: "reacted", kind: "done" };
    case "skipped":
      return { label: "Skipped", labelKey: "skipped", kind: "off" };
    case "error":
      return { label: "Error", labelKey: "error", kind: "failed" };
    case "unheard":
      return { label: "Nobody listened", labelKey: "unheard", kind: "draft" };
    case "batched":
      return { label: "In a batch", labelKey: "batched", kind: "scheduled" };
    default:
      return {
        label: "Unknown outcome",
        labelKey: "unknown",
        kind: "attention",
      };
  }
}

/**
 * What the platform did with one event (the workspace feed's status): queued
 * until the router matched it, in flight until every subscriber reacted.
 */
export function getEventProcessingStatusPresentation(
  status: string
): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "queued":
      return { label: "Queued", labelKey: "queued", kind: "queued" };
    case "processing":
      return { label: "Processing", labelKey: "processing", kind: "running" };
    case "handled":
      return { label: "Handled", labelKey: "handled", kind: "done" };
    case "error":
      return { label: "Error", labelKey: "error", kind: "failed" };
    case "no_handlers":
      return { label: "No handlers", labelKey: "no_handlers", kind: "off" };
    case "skipped":
      return { label: "Skipped", labelKey: "skipped", kind: "cancelled" };
    default:
      return { label: "Unknown", labelKey: "unknown", kind: "attention" };
  }
}

export function getTriggerExecutionStatusPresentation(
  status: string
): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "completed":
      return { label: "Completed", labelKey: "completed", kind: "done" };
    case "success":
      return { label: "Success", labelKey: "success", kind: "done" };
    case "running":
    case "in_progress":
      return { label: "Running", labelKey: "running", kind: "running" };
    case "pending":
      return { label: "Pending", labelKey: "pending", kind: "queued" };
    case "failed":
      return { label: "Failed", labelKey: "failed", kind: "failed" };
    case "error":
      return { label: "Error", labelKey: "error", kind: "failed" };
    case "timeout":
      return { label: "Timed out", labelKey: "timeout", kind: "failed" };
    case "cancelled":
      return { label: "Cancelled", labelKey: "cancelled", kind: "cancelled" };
    case "skipped":
      return { label: "Skipped", labelKey: "skipped", kind: "off" };
    case "batched":
      return { label: "In a batch", labelKey: "batched", kind: "scheduled" };
    default:
      return fallbackStatusPresentation(status);
  }
}

export function getAgentStatusPresentation(status: string): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "active":
      return { label: "Active", kind: "active" };
    case "running":
      return { label: "Running", kind: "running" };
    case "paused":
      return { label: "Paused", kind: "paused" };
    case "inactive":
    case "disabled":
      return { label: "Inactive", kind: "off" };
    case "archived":
      return { label: "Archived", kind: "off" };
    case "error":
    case "failed":
      return { label: "Error", kind: "failed" };
    default:
      return fallbackStatusPresentation(status);
  }
}

export function getPaymentStatusPresentation(
  status: string
): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "completed":
    case "success":
    case "paid":
    case "settled":
    case "confirmed":
      return { label: "Completed", kind: "done" };
    // Settlement in flight.
    case "pending":
    case "processing":
      return { label: "Pending", kind: "running" };
    case "failed":
    case "error":
      return { label: "Failed", kind: "failed" };
    case "cancelled":
    case "refunded":
      return { label: "Cancelled", kind: "cancelled" };
    default:
      return fallbackStatusPresentation(status);
  }
}

export function getPolicyStatusPresentation(
  status: string
): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "enabled":
    case "active":
      return { label: "Enabled", kind: "active" };
    case "disabled":
    case "inactive":
      return { label: "Disabled", kind: "off" };
    default:
      return fallbackStatusPresentation(status);
  }
}

export function getBillingStatusPresentation(
  status: string
): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "active":
      return { label: "Active", kind: "active" };
    case "trialing":
      return { label: "Trialing", kind: "active" };
    case "past_due":
      return { label: "Past due", kind: "attention" };
    case "canceled":
    case "cancelled":
      return { label: "Canceled", kind: "cancelled" };
    default:
      return fallbackStatusPresentation(status);
  }
}

/** An installed catalog skill whose registry has a newer version (ADR-0044). */
export function getSkillUpdateStatusPresentation(skill: {
  update_available?: boolean | null;
}): StatusPresentation | null {
  return skill.update_available
    ? {
        label: "Update available",
        labelKey: "updateAvailable",
        kind: "attention",
      }
    : null;
}

/** An installed catalog skill its registry no longer publishes; it keeps working. */
export function getSkillSourceStatusPresentation(skill: {
  removed_upstream?: boolean | null;
}): StatusPresentation | null {
  return skill.removed_upstream
    ? { label: "Removed upstream", labelKey: "removedUpstream", kind: "off" }
    : null;
}

/** What updating one installed skill did, as POST /skills/update-all reports it. */
export function getSkillUpdateResultPresentation(
  status: string
): StatusPresentation {
  switch (normalizeStatus(status)) {
    case "updated":
      return { label: "Updated", labelKey: "updated", kind: "done" };
    case "up_to_date":
      return { label: "Up to date", labelKey: "upToDate", kind: "active" };
    case "customized":
      return { label: "Customized", labelKey: "customized", kind: "attention" };
    case "failed":
      return { label: "Failed", labelKey: "failed", kind: "failed" };
    default:
      return fallbackStatusPresentation(status);
  }
}

/** Whether a registry's index is current: off, last sync failed, synced, never. */
export function getRegistrySyncStatusPresentation(registry: {
  is_active: boolean;
  last_synced_at?: string | null;
  last_sync_error?: string | null;
}): StatusPresentation {
  if (!registry.is_active)
    return { label: "Off", labelKey: "off", kind: "off" };
  if (registry.last_sync_error) {
    return { label: "Sync failed", labelKey: "failed", kind: "failed" };
  }
  if (registry.last_synced_at) {
    return { label: "Synced", labelKey: "synced", kind: "done" };
  }
  return { label: "Never synced", labelKey: "never", kind: "draft" };
}
