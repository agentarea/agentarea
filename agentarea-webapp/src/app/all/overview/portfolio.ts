import type { DashboardResponse } from "@/api/client";
import type { StatusKind } from "@/lib/status";

/**
 * How a business stands, worst first: a run failed or was blocked in the last
 * day; a person is waiting to decide; it works (runs now or finished this
 * week); or it has gone quiet.
 */
export type PortfolioState = "failing" | "waiting" | "working" | "idle";

export const PORTFOLIO_STATE_KIND: Record<PortfolioState, StatusKind> = {
  failing: "failed",
  waiting: "attention",
  working: "active",
  idle: "off",
};

export type WorkspaceSummary = {
  state: PortfolioState;
  running: number;
  /** Runs waiting on a person: approvals, answers, continuations. */
  waiting: number;
  /** Runs that failed or were blocked in the last 24 hours, and exhausted wallets. */
  failures: number;
  /** Connections and triggers that are broken. Not a failing business on its own: one stays broken for weeks. */
  broken: number;
  lastFinishedAt: string | null;
  spendMtd: number;
  projectedEom: number | null;
};

const WEEK_MS = 7 * 24 * 60 * 60 * 1000;

export function summarizeWorkspace(
  dashboard: DashboardResponse,
  now: Date
): WorkspaceSummary {
  const { blockers, health, spend } = dashboard;
  const running = dashboard.active_tasks.length;
  const waiting = blockers.hitl.length + blockers.awaiting_continuation.length;
  const failures =
    blockers.failed_24h.length +
    blockers.blocked_24h.length +
    blockers.wallet_exhausted.length;
  const broken = health.connections.length + health.triggers.length;

  let lastFinishedAt: string | null = null;
  for (const task of dashboard.recent_tasks) {
    if (
      task.finished_at &&
      (!lastFinishedAt ||
        Date.parse(task.finished_at) > Date.parse(lastFinishedAt))
    ) {
      lastFinishedAt = task.finished_at;
    }
  }
  const finishedThisWeek =
    lastFinishedAt !== null &&
    now.getTime() - Date.parse(lastFinishedAt) < WEEK_MS;

  const state: PortfolioState =
    failures > 0
      ? "failing"
      : waiting > 0
        ? "waiting"
        : running > 0 || finishedThisWeek
          ? "working"
          : "idle";

  return {
    state,
    running,
    waiting,
    failures,
    broken,
    lastFinishedAt,
    // Money arrives as decimal strings; numbers are only for display.
    spendMtd: Number(spend.mtd_usd),
    projectedEom:
      spend.projected_eom_usd == null ? null : Number(spend.projected_eom_usd),
  };
}
