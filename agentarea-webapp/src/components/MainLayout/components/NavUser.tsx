"use client";

import { useLocale, useTranslations } from "next-intl";
import { CreditCard, LogOut, Settings } from "lucide-react";
import { PersonAvatar } from "@/components/PersonAvatar";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar";
import Link from "@/components/WorkspaceLink";
import { useAuth } from "@/hooks/useAuth";
import { useBalance } from "@/hooks/useBalance";
import { APP_VERSION } from "@/lib/app-version";
import { formatMoney } from "@/lib/money";
import { useWorkspaceBillingUrl } from "@/lib/use-billing-url";
import { cn } from "@/lib/utils";
import { ThemeSwitch } from "./ThemeSwitch";

export function NavUser() {
  const t = useTranslations("NavUser");
  // Empty on any deployment that does not sell, which is the open default,
  // and off a workspace page.
  const billingUrl = useWorkspaceBillingUrl();
  const locale = useLocale();
  const balance = useBalance();
  const balanceExhausted =
    balance.status === "ready" && balance.balance.exhausted;
  const balanceAmount =
    balance.status === "ready" && balance.balance.amount !== null
      ? formatMoney(
          Number(balance.balance.amount),
          balance.balance.currency,
          locale
        )
      : null;
  const { isMobile } = useSidebar();
  const { user: authUser, isLoaded, signOut } = useAuth();
  const user = authUser
    ? {
        id: authUser.id,
        name: authUser.name || "User",
        email: authUser.email || "",
        avatar: authUser.image || "",
      }
    : null;

  const handleLogout = async () => {
    await signOut();
  };

  if (!isLoaded) {
    return null;
  }

  if (!user) {
    return null;
  }

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <SidebarMenuButton
              size="lg"
              className="!h-auto gap-2.5 py-1.5 data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground transition-colors duration-200 hover:bg-zinc-100 dark:hover:bg-zinc-800"
            >
              <PersonAvatar
                id={user.id}
                name={user.name}
                src={user.avatar}
                size={28}
              />
              <div className="grid flex-1 text-left leading-tight">
                <span className="truncate text-[13px] font-semibold text-zinc-900 dark:text-zinc-100">
                  {user.name}
                </span>
                <span className="truncate text-[11px] text-muted-foreground">
                  {user.email}
                </span>
              </div>
              {/* <ChevronsUpDown className="ml-auto size-4" /> */}
            </SidebarMenuButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent
            className="w-(--radix-dropdown-menu-trigger-width) min-w-56 rounded-lg"
            side={isMobile ? "bottom" : "right"}
            align="end"
            sideOffset={4}
          >
            <DropdownMenuLabel className="p-0 font-normal">
              <div className="flex items-center gap-2 px-1 py-1.5 text-left text-sm">
                <PersonAvatar
                  id={user.id}
                  name={user.name}
                  src={user.avatar}
                  size={32}
                />
                <div className="grid flex-1 text-left text-sm leading-tight">
                  <span className="truncate font-medium">{user.name}</span>
                  <span className="truncate text-xs">{user.email}</span>
                </div>
              </div>
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
            {/* <DropdownMenuGroup>
              <DropdownMenuItem>
                <Sparkles />
                Upgrade to Pro
              </DropdownMenuItem>
            </DropdownMenuGroup>
            <DropdownMenuSeparator /> */}
            <DropdownMenuGroup>
              <DropdownMenuItem asChild className="cursor-pointer">
                <Link href="/settings" className="flex w-full items-center">
                  <Settings className="mr-2 size-4" />
                  {t("settings")}
                </Link>
              </DropdownMenuItem>
              {billingUrl ? (
                <DropdownMenuItem asChild className="cursor-pointer">
                  <Link href={billingUrl} className="flex w-full items-center">
                    <CreditCard className="mr-2 size-4" />
                    {t("billing")}
                    {balanceAmount ? (
                      <span
                        className={cn(
                          "ml-auto text-xs tabular-nums",
                          balanceExhausted
                            ? "text-red-600 dark:text-red-400"
                            : "text-muted-foreground"
                        )}
                      >
                        {balanceAmount}
                      </span>
                    ) : null}
                  </Link>
                </DropdownMenuItem>
              ) : null}
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <ThemeSwitch />
            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={handleLogout}>
              <LogOut className="mr-2 size-4" />
              {t("logout")}
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <div className="px-2 py-1 text-[10px] text-muted-foreground">
              AgentArea v{APP_VERSION}
            </div>
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}
