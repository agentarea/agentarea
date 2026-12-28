import type { BalanceResponse } from "@/api/client/types.gen";

/** The month's free compute of a payer without a plan, as a share of what the month gives. */
export interface FreeCompute {
  /** Whole percent used: 100 only once nothing is left. */
  percent: number;
  renewsAt: Date;
  used: boolean;
}

export function freeCompute(balance: BalanceResponse): FreeCompute | null {
  const free = balance.free_compute;
  if (!free) return null;
  const left = Number(free.left);
  const used = left <= 0;
  return {
    percent: used
      ? 100
      : Math.min(99, Math.round((1 - left / Number(free.monthly)) * 100)),
    renewsAt: new Date(free.renews_at),
    used,
  };
}

/**
 * Whether the workspace lives on free compute alone: no plan and no money, so
 * models on the deployment's keys do not run, and its own do.
 */
export function onlyOwnModelsRun(balance: BalanceResponse): boolean {
  return balance.exhausted && balance.free_compute != null;
}

/** The day free compute renews. It renews at midnight UTC, so it is read in UTC. */
export function renewalDay(at: Date, locale: string): string {
  return new Intl.DateTimeFormat(locale, {
    day: "numeric",
    month: "long",
    timeZone: "UTC",
  }).format(at);
}
