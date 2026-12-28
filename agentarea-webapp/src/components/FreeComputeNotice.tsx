"use client";

import { useLocale, useTranslations } from "next-intl";
import NoticeBanner from "@/components/NoticeBanner";
import { Button } from "@/components/ui/button";
import Link from "@/components/WorkspaceLink";
import { useBalance } from "@/hooks/useBalance";
import { freeCompute, renewalDay } from "@/lib/free-compute";
import { formatMoney } from "@/lib/money";
import { useWorkspaceBillingUrl } from "@/lib/use-billing-url";

/** The month's free credits: what is left and what they pay for, or when they renew. */
export function FreeComputeNotice({ className }: { className?: string }) {
  const t = useTranslations("Balance");
  const locale = useLocale();
  const state = useBalance();
  const billingUrl = useWorkspaceBillingUrl();

  if (state.status !== "ready") return null;
  const { balance } = state;
  const free = freeCompute(balance);
  if (!free) return null;

  const money = (amount: number) =>
    formatMoney(amount, balance.currency, locale);
  const payer = balance.viewer_is_payer;

  return (
    <NoticeBanner
      title={
        free.used
          ? t("freeUsedTitle")
          : t("freeTitle", {
              left: money(free.left),
              monthly: money(free.monthly),
            })
      }
      className={className}
      action={
        payer && billingUrl ? (
          <Button asChild size="xs">
            <Link href={billingUrl}>{t("choosePlan")}</Link>
          </Button>
        ) : undefined
      }
    >
      {free.used
        ? t(payer ? "freeUsedPayer" : "freeUsedMember", {
            date: renewalDay(free.renewsAt, locale),
          })
        : t("freeBody")}
    </NoticeBanner>
  );
}
