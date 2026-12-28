"use client";

import { useLocale, useTranslations } from "next-intl";
import { Wallet } from "lucide-react";
import {
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import Link from "@/components/WorkspaceLink";
import { useBalance } from "@/hooks/useBalance";
import { formatMoney } from "@/lib/money";
import { useWorkspaceBillingUrl } from "@/lib/use-billing-url";
import { cn } from "@/lib/utils";
import { navItemClassName } from "./NavMain";

const LOW_RUNWAY_DAYS = 3;

/**
 * The balance as a sidebar row above Help: the amount, and a dot on the icon
 * when it runs low (amber) or is out (red). While it needs money the row leads
 * to top-up, otherwise to Budgets. A member who does not pay sees the row only
 * once the balance is out. A workspace nobody pays for says it is free instead
 * of an amount. Nothing on a deployment that sells none.
 */
export function SidebarBalance() {
  const t = useTranslations("Balance");
  const locale = useLocale();
  const state = useBalance();
  const billingUrl = useWorkspaceBillingUrl();

  if (state.status !== "ready") return null;
  const balance = state.balance;
  const payer = balance.viewer_is_payer;
  const free = balance.locked;
  if (!payer && !balance.exhausted && !free) return null;

  const days = balance.runway_days != null ? Number(balance.runway_days) : null;
  const exhausted = balance.exhausted && !free;
  const low =
    !balance.exhausted && !free && days != null && days < LOW_RUNWAY_DAYS;
  const alert = exhausted || low;
  const href = (alert || free) && payer && billingUrl ? billingUrl : "/budgets";

  const amount = free
    ? t("free")
    : payer && balance.amount !== null
      ? formatMoney(
          Math.floor(Number(balance.amount)),
          balance.currency,
          locale,
          { compact: true }
        )
      : null;

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <SidebarMenuButton
          asChild
          tooltip={[t("label"), amount].filter(Boolean).join(" ")}
          className={navItemClassName}
        >
          <Link href={href}>
            <span className="relative flex shrink-0">
              <Wallet
                className="size-4 text-muted-foreground"
                strokeWidth={1.75}
              />
              {alert && (
                <span
                  aria-hidden
                  className={cn(
                    "absolute -right-0.5 -top-0.5 size-1.5 rounded-full ring-2 ring-sidebar",
                    exhausted ? "bg-status-danger" : "bg-primary"
                  )}
                />
              )}
            </span>
            <span>{t("label")}</span>
            {amount && (
              <span
                className={cn(
                  "ml-auto tabular-nums",
                  exhausted
                    ? "font-medium text-status-danger"
                    : "text-muted-foreground"
                )}
              >
                {amount}
              </span>
            )}
          </Link>
        </SidebarMenuButton>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}
