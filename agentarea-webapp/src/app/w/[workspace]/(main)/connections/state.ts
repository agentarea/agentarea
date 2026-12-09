import type { StatusKind } from "@/lib/status";
import { readLastDispatch } from "./usage";

/**
 * One verdict per connection, built from the two facts the platform actually
 * records:
 *
 * - `verification` — a setup-time probe. It is written on create, on an
 *   explicit re-verify, and by the monitor sweep, which only picks up
 *   `never_attempted` docker/command rows. A `succeeded` verification is never
 *   refreshed, so on its own it says "this was configured correctly once".
 * - `last_dispatch` — the outcome of the last real tool call, written on every
 *   dispatch.
 *
 * Neither is liveness: MCP workloads start on demand and are reaped when idle,
 * so "connected" is not a state this product has.
 */
export type ConnectionStateKey =
  | "verifying"
  | "broken"
  | "failing"
  | "working"
  | "ready"
  | "unconfigured";

export interface ConnectionState {
  key: ConnectionStateKey;
  kind: StatusKind;
  /** Timestamp of the signal this verdict came from, when known. */
  at: string | null;
  /** Why it fails, as the last call or the probe reported it. */
  error: string | null;
}

const KINDS: Record<ConnectionStateKey, StatusKind> = {
  verifying: "running",
  broken: "failed",
  failing: "failed",
  working: "active",
  ready: "queued",
  unconfigured: "attention",
};

function state(
  key: ConnectionStateKey,
  at: string | null,
  error: string | null = null
): ConnectionState {
  return { key, at, error, kind: KINDS[key] };
}

interface VerificationLike {
  status?: string;
  at?: string | null;
  error?: { message?: string } | string | null;
}

function verificationError(v: VerificationLike | null): string | null {
  const e = v?.error;
  if (!e) return null;
  return typeof e === "string" ? e : (e.message ?? null);
}

export function getMcpConnectionState(instance: {
  verification?: unknown;
  last_dispatch?: unknown;
  tools?: unknown;
  json_spec?: Record<string, unknown> | null;
  toolCount: number;
}): ConnectionState {
  const verification = (instance.verification ??
    null) as VerificationLike | null;
  const dispatch = readLastDispatch(instance.last_dispatch);
  const verifiedAt = verification?.at ?? null;

  if (verification?.status === "in_progress") {
    return state("verifying", verifiedAt);
  }

  const dispatchState = dispatch
    ? dispatch.status === "succeeded"
      ? state("working", dispatch.at)
      : state("failing", dispatch.at, dispatch.error)
    : null;

  if (verification?.status === "failed") {
    // Both signals exist and disagree: the newer one is the current truth. A
    // probe that failed after the last successful call means it is broken now;
    // a call that succeeded after a failed probe means the probe is stale.
    const dispatchIsNewer =
      dispatchState?.at && verifiedAt && dispatchState.at > verifiedAt;
    return dispatchIsNewer
      ? dispatchState
      : state("broken", verifiedAt, verificationError(verification));
  }

  if (dispatchState) return dispatchState;
  if (instance.toolCount > 0) return state("ready", verifiedAt);
  return state("unconfigured", verifiedAt);
}

/**
 * An OpenAPI connection's own status decides while it is importing or broken;
 * otherwise its last successful call, recorded like an MCP instance's
 * `last_dispatch`, separates a working connection from one never called.
 */
export function getOpenApiConnectionState(
  displayStatus: string,
  toolCount: number,
  lastDispatch: unknown
): ConnectionState {
  switch (displayStatus) {
    case "pending":
    case "importing":
    case "in_progress":
      return state("verifying", null);
    case "error":
    case "failed":
      return state("broken", null);
  }
  const dispatch = readLastDispatch(lastDispatch);
  if (dispatch) {
    return dispatch.status === "succeeded"
      ? state("working", dispatch.at)
      : state("failing", dispatch.at, dispatch.error);
  }
  return toolCount > 0 ? state("ready", null) : state("unconfigured", null);
}
