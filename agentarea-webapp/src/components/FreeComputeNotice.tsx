"use client";

import { useLocale, useTranslations } from "next-intl";
import NoticeBanner from "@/components/NoticeBanner";
import { Button } from "@/components/ui/button";
import Link from "@/components/WorkspaceLink";
import { useBalance } from "@/hooks/useBalance";
import { freeCompute, onlyOwnModelsRun, renewalDay } from "@/lib/free-compute";
import { useWorkspaceBillingUrl } from "@/lib/use-billing-url";

/** Says that the month's free compute is used up, when no money takes over from it. */
export function FreeComputeNotice({ className }: { className?: string }) {
  const t = useTranslations("Balance");
  const locale = useLocale();
  const state = useBalance();
  const billingUrl = useWorkspaceBillingUrl();

  if (state.status !== "ready" || !onlyOwnModelsRun(state.balance)) return null;
  const free = freeCompute(state.balance);
  if (!free?.used) return null;

  return (
    <NoticeBanner
      title={t("freeUsedTitle")}
      className={className}
      action={
        state.balance.viewer_is_payer && billingUrl ? (
          <Button asChild size="xs">
            <Link href={billingUrl}>{t("choosePlan")}</Link>
          </Button>
        ) : undefined
      }
    >
      {t("freeUsedBody", { date: renewalDay(free.renewsAt, locale) })}
    </NoticeBanner>
  );
}
