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
  /** Spend of each of the last 30 days, today last. */
  daily: DaySpend[];
  /** Runs that ended on each of the last 30 days, today last. */
  tasks: DayTasks[];
};

export type DaySpend = { date: string; usd: number };
export type DayTasks = { date: string; done: number; failed: number };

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
    daily: dashboard.daily_spend.map(({ date, usd }) => ({
      date,
      usd: Number(usd),
    })),
    tasks: dashboard.daily_tasks.map(({ date, completed, failed }) => ({
      date,
      done: completed,
      failed,
    })),
  };
}

const STATE_ORDER: PortfolioState[] = ["failing", "waiting", "working", "idle"];

/** Who needs a look first, then who spends most; one that did not load comes after those in trouble. */
export function byAttention(
  a: WorkspaceSummary | null,
  b: WorkspaceSummary | null
): number {
  const rank = (s: WorkspaceSummary | null) =>
    s ? STATE_ORDER.indexOf(s.state) : 1.5;
  return rank(a) - rank(b) || (b?.spendMtd ?? 0) - (a?.spendMtd ?? 0);
}

/** Every business's spend added up day by day, oldest first. */
export function totalByDay(series: DaySpend[][]): DaySpend[] {
  const total = new Map<string, number>();
  for (const { date, usd } of series.flat()) {
    total.set(date, (total.get(date) ?? 0) + usd);
  }
  return [...total]
    .map(([date, usd]) => ({ date, usd }))
    .sort((a, b) => a.date.localeCompare(b.date));
}

/** Every business's ended runs added up day by day, oldest first. */
export function totalTasksByDay(series: DayTasks[][]): DayTasks[] {
  const total = new Map<string, DayTasks>();
  for (const { date, done, failed } of series.flat()) {
    const day = total.get(date) ?? { date, done: 0, failed: 0 };
    total.set(date, {
      date,
      done: day.done + done,
      failed: day.failed + failed,
    });
  }
  return [...total.values()].sort((a, b) => a.date.localeCompare(b.date));
}

const WEEK_DAYS = 7;
/** A smaller swing than this is a week being a week. */
const NOTABLE_CHANGE = 1.5;
/** The part of everyone's spend a swing must move to be worth a line. */
const NOTABLE_SHARE = 0.1;

/**
 * How a business's last seven full days compare with the seven before (2 is
 * twice as much), when that is worth saying: the swing is large, and it moves
 * a tenth of what all businesses spent, so cents going to nothing stay quiet.
 * Today is left out, since a day half over always looks like a fall.
 */
export function notableWeekChange(
  daily: DaySpend[],
  overall: DaySpend[]
): number | null {
  const full = daily.slice(0, -1);
  if (full.length < WEEK_DAYS * 2) return null;
  const sum = (days: DaySpend[]) => days.reduce((all, d) => all + d.usd, 0);
  const before = sum(full.slice(-WEEK_DAYS * 2, -WEEK_DAYS));
  const now = sum(full.slice(-WEEK_DAYS));
  if (before === 0) return null;
  const everyone = sum(overall.slice(0, -1).slice(-WEEK_DAYS * 2));
  if (Math.abs(now - before) < everyone * NOTABLE_SHARE) return null;
  const change = now / before;
  return change >= NOTABLE_CHANGE || change <= 1 / NOTABLE_CHANGE
    ? change
    : null;
}
