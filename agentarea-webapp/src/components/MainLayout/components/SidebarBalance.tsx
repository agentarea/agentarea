"use client";

import { useLocale, useTranslations } from "next-intl";
import { Wallet } from "lucide-react";
import {
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import Link from "@/components/WorkspaceLink";
import { useBalance, usePayer } from "@/hooks/useBalance";
import { freeCompute, onlyOwnModelsRun } from "@/lib/free-compute";
import { formatMoney } from "@/lib/money";
import { useWorkspaceBillingUrl } from "@/lib/use-billing-url";
import { cn } from "@/lib/utils";
import { navItemClassName } from "./NavMain";

const LOW_RUNWAY_DAYS = 3;

/**
 * The balance as a sidebar row above Help: the amount, and a dot on the icon
 * when it runs low (amber) or is out (red). While it needs money the row leads
 * to top-up, otherwise to Budgets. A member who does not pay sees the row only
 * once the balance is out. On free compute alone the row is the share used.
 * Under it is whose account pays. Nothing on a deployment that sells none.
 */
export function SidebarBalance() {
  const t = useTranslations("Balance");
  const locale = useLocale();
  const state = useBalance();
  const billingUrl = useWorkspaceBillingUrl();
  const account = usePayer();

  if (state.status !== "ready") return null;
  const balance = state.balance;
  const payer = balance.viewer_is_payer;
  const free = onlyOwnModelsRun(balance) ? freeCompute(balance) : null;
  const exhausted = free ? free.used : balance.exhausted;
  if (!payer && !exhausted) return null;

  const days = balance.runway_days != null ? Number(balance.runway_days) : null;
  const low = !free && !exhausted && days != null && days < LOW_RUNWAY_DAYS;
  const alert = exhausted || low;
  const href = alert && payer && billingUrl ? billingUrl : "/budgets";

  let amount: string | null = null;
  if (free) {
    amount = `${free.percent}%`;
  } else if (payer && balance.amount !== null) {
    amount = formatMoney(
      Math.floor(Number(balance.amount)),
      balance.currency,
      locale,
      { compact: true }
    );
  }
  const label = t(free ? "free" : "label");

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <SidebarMenuButton
          asChild
          tooltip={[label, amount].filter(Boolean).join(" ")}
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
            <span>{label}</span>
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
        {account && (
          <p
            title={t("paidFrom", { account })}
            className="truncate pb-1 pl-8 pr-2 text-caption text-muted-foreground group-data-[collapsible=icon]:hidden"
          >
            {t("paidBy", { account })}
          </p>
        )}
      </SidebarMenuItem>
    </SidebarMenu>
  );
}
