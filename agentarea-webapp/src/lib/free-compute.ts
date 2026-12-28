import type { BalanceResponse } from "@/api/client/types.gen";

/**
 * What a payer without a plan has of the month's free credits, or null when
 * money in the balance or a plan pays instead. `used`: nothing is left, and
 * billing refuses every run until they renew.
 */
export interface FreeCompute {
  left: number;
  monthly: number;
  renewsAt: Date;
  used: boolean;
}

export function freeCompute(balance: BalanceResponse): FreeCompute | null {
  const free = balance.free_compute;
  if (!free || (!balance.exhausted && !balance.locked)) return null;
  return {
    left: Number(free.left),
    monthly: Number(free.monthly),
    renewsAt: new Date(free.renews_at),
    used: balance.locked,
  };
}

/** The day free credits renew. They renew at midnight UTC, so it is read in UTC. */
export function renewalDay(at: Date, locale: string): string {
  return new Intl.DateTimeFormat(locale, {
    day: "numeric",
    month: "long",
    timeZone: "UTC",
  }).format(at);
}
