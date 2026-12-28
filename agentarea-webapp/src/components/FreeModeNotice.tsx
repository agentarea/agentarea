"use client";

import { useTranslations } from "next-intl";
import NoticeBanner from "@/components/NoticeBanner";
import { Button } from "@/components/ui/button";
import Link from "@/components/WorkspaceLink";
import { useBalance } from "@/hooks/useBalance";
import { useWorkspaceBillingUrl } from "@/lib/use-billing-url";

/**
 * What works in a workspace nobody pays for: billing refuses its model calls,
 * while connections on its own keys still answer. Nothing anywhere else.
 */
export function FreeModeNotice({ className }: { className?: string }) {
  const t = useTranslations("Balance");
  const state = useBalance();
  const billingUrl = useWorkspaceBillingUrl();

  if (state.status !== "ready" || !state.balance.locked) return null;
  const payer = state.balance.viewer_is_payer;

  return (
    <NoticeBanner
      title={t("freeTitle")}
      className={className}
      action={
        payer && billingUrl ? (
          <Button asChild size="xs">
            <Link href={billingUrl}>{t("subscribe")}</Link>
          </Button>
        ) : undefined
      }
    >
      {t(payer ? "freePayer" : "freeMember")}
    </NoticeBanner>
  );
}
