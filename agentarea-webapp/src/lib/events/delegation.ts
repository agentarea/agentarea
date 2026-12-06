import { DELEGATION_COMPLETED, DELEGATION_FAILED, type Part } from "./contract";

export type DelegationStatus = "running" | "completed" | "failed" | "cancelled";

/** A subtask handed to another agent, as its delegation events tell it. */
export interface Delegation {
  agentId: string | null;
  agentName: string;
  message: string | null;
  childTaskId: string | null;
  status: DelegationStatus;
  /** What the parent set aside for the subtask; null on events that predate it. */
  reserved: number | null;
  /** What the subtask spent; null until it ends, or on events that predate it. */
  spent: number | null;
  error: string | null;
  remote: boolean;
}

function asStr(value: unknown): string | null {
  return typeof value === "string" && value.trim() ? value.trim() : null;
}

function asAmount(value: unknown): number | null {
  if (value === null || value === undefined || value === "") return null;
  const n = Number(value);
  return Number.isFinite(n) ? n : null;
}

function statusOf(part: Part): DelegationStatus {
  if (part.eventType === DELEGATION_COMPLETED) {
    return part.data.success === false ? "failed" : "completed";
  }
  if (part.eventType === DELEGATION_FAILED) {
    return part.data.cancelled === true ? "cancelled" : "failed";
  }
  return "running";
}

export function delegationOf(part: Part): Delegation | null {
  if (part.kind !== "delegation") return null;
  const d = part.data;
  return {
    agentId: asStr(d.target_agent_id),
    agentName: asStr(d.target_agent_name) ?? asStr(d.tool_name) ?? "agent",
    message: asStr(d.message),
    childTaskId: asStr(d.child_task_id) ?? asStr(d.remote_task_id),
    status: statusOf(part),
    reserved: asAmount(d.reserved_budget),
    spent: asAmount(d.child_cost ?? d.service_cost),
    error: asStr(d.error),
    remote: d.remote === true,
  };
}

export function delegationsOf(parts: Part[]): Delegation[] {
  return parts.flatMap((part) => {
    const delegation = delegationOf(part);
    return delegation ? [delegation] : [];
  });
}
