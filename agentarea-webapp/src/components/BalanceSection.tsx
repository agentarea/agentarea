"use client";

import { useLocale, useTranslations } from "next-intl";
import { CreditCard } from "lucide-react";
import { BoardSectionHeader } from "@/components/board";
import { CapMeter } from "@/components/CapMeter";
import { Button } from "@/components/ui/button";
import { StatusIndicator } from "@/components/ui/status-indicator";
import Link from "@/components/WorkspaceLink";
import { useBalance, usePayer } from "@/hooks/useBalance";
import { freeCompute, onlyOwnModelsRun, renewalDay } from "@/lib/free-compute";
import { formatMoney } from "@/lib/money";
import { useWorkspaceBillingUrl } from "@/lib/use-billing-url";
import { cn } from "@/lib/utils";

const LOW_RUNWAY_DAYS = 3;

/** The payer's balance as its own board section; nothing on a deployment that sells none. */
export function BalanceSection({ className }: { className?: string }) {
  const t = useTranslations("Balance");
  const locale = useLocale();
  const state = useBalance();
  const billingUrl = useWorkspaceBillingUrl();
  const account = usePayer();

  if (state.status === "none") return null;

  const balance = state.status === "ready" ? state.balance : null;
  const canTopUp = Boolean(billingUrl && balance?.viewer_is_payer);

  const free = balance ? freeCompute(balance) : null;
  // Without a plan and money the free share is all there is to show.
  const freeOnly = balance !== null && onlyOwnModelsRun(balance);

  let value: string;
  let hint: string | null = null;
  if (!balance) {
    value = t("unavailable");
  } else if (free && freeOnly) {
    value = `${free.percent}%`;
    hint = t("freeShare");
  } else if (balance.amount === null) {
    value = balance.exhausted ? t("exhaustedShort") : t("paidByOwner");
  } else {
    value = formatMoney(Number(balance.amount), balance.currency, locale);
    if (balance.exhausted) hint = t("exhaustedHint");
  }

  let runway: { text: string; low: boolean } | null = null;
  if (
    balance?.runway_days != null &&
    balance.spend_per_day != null &&
    !balance.exhausted
  ) {
    const days = Number(balance.runway_days);
    const perDay = formatMoney(
      Number(balance.spend_per_day),
      balance.currency,
      locale
    );
    runway = {
      text:
        days < 1
          ? t("runwayUnderDay", { perDay })
          : t("runway", { days: Math.floor(days), perDay }),
      low: days < LOW_RUNWAY_DAYS,
    };
  }

  return (
    <div
      className={cn(
        "border-b border-dashed border-border px-10 pb-7 pt-7",
        className
      )}
    >
      <BoardSectionHeader
        icon={<CreditCard />}
        color="hsl(var(--foreground))"
        title={t("label")}
        meta={
          canTopUp && billingUrl ? (
            <Button asChild size="sm">
              <Link href={billingUrl}>
                {t(freeOnly ? "choosePlan" : "topUp")}
              </Link>
            </Button>
          ) : undefined
        }
      />
      <div className="mt-2.5 flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <span
          className={cn(
            "tabular-nums",
            freeOnly || balance?.amount != null
              ? "text-page-title font-semibold leading-none tracking-[-0.03em]"
              : "text-body text-muted-foreground"
          )}
        >
          {value}
        </span>
        {hint ? (
          <span className="text-compact text-muted-foreground">{hint}</span>
        ) : null}
      </div>
      {account ? (
        <p className="mt-1.5 text-compact text-muted-foreground">
          {t("paidFrom", { account })}
        </p>
      ) : null}
      {runway ? (
        <div className="mt-1.5 text-compact tabular-nums text-muted-foreground">
          {runway.low ? (
            <StatusIndicator
              kind="attention"
              size="sm"
              className="text-compact text-foreground"
            >
              {runway.text}
            </StatusIndicator>
          ) : (
            runway.text
          )}
        </div>
      ) : null}
      {free ? (
        <>
          {freeOnly ? null : (
            <p className="mt-4 text-compact tabular-nums">
              {t("freeTitle", { percent: free.percent })}
            </p>
          )}
          <CapMeter pct={free.percent} className="mt-3 h-[7px]" />
          <p className="mt-2.5 text-compact text-muted-foreground">
            {t("freeBody", {
              date: renewalDay(free.renewsAt, locale),
            })}
          </p>
        </>
      ) : null}
    </div>
  );
}
