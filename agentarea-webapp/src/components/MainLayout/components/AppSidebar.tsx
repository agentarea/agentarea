"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import { AppWindow, SquarePen } from "lucide-react";
import { getInboxCountAction } from "@/components/Approvals/actions";
import { usePageNavSection } from "@/components/MainLayout/PageNavSection";
import { useSidebarPins } from "@/components/SidebarPins/SidebarPinsProvider";
import { Kbd } from "@/components/ui/kbd";
import {
  SidebarGroup,
  SidebarHeader,
  SidebarMenuButton,
  useSidebar,
} from "@/components/ui/sidebar";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import Link from "@/components/WorkspaceLink";
import { useWorkspacePathname } from "@/hooks/useWorkspaceNavigation";
import { cn } from "@/lib/utils";
import {
  navSectionsForAccess,
  type WorkspaceAccess,
} from "@/lib/workspace-access";
import type { Workspace } from "@/lib/workspaces";
import { AppSidebarFooter } from "./AppSidebarFooter";
import { NavHelp } from "./NavHelp";
import { navItemClassName, NavMain } from "./NavMain";
import { NavSearch } from "./NavSearch";
import { SidebarBalance } from "./SidebarBalance";
import { SidebarNavScroll } from "./SidebarNavScroll";
import { TeamSwitcher } from "./TeamSwitcher";

// New task sits beside the search field and is framed like it: an action, not
// one more nav row.
const headerButtonClassName =
  "border border-sidebar-border bg-background shadow-sm hover:bg-zinc-50 dark:bg-zinc-900 dark:hover:bg-zinc-800";

interface AppSidebarData {
  navSections: React.ComponentProps<typeof NavMain>["sections"];
}

export function AppSidebarContent({
  data,
  workspaces,
  access,
}: {
  data: AppSidebarData;
  workspaces: Workspace[];
  access?: WorkspaceAccess;
}) {
  const selected = access === "selected";
  const { pins } = useSidebarPins();
  // What the person pinned sits under the daily pages, in their order.
  const navSections = React.useMemo(() => {
    const sections = navSectionsForAccess(access, data.navSections);
    if (selected || pins.length === 0) return sections;
    const pinned = {
      labelKey: "pinned",
      collapsible: false,
      items: pins.map((pin) => ({
        title: pin.title,
        url: pin.url,
        icon: AppWindow,
      })),
    };
    return [sections[0], pinned, ...sections.slice(1)];
  }, [access, data.navSections, pins, selected]);
  // The open page's own sections (an agent's pages) go under the main rows.
  // Search keeps to the workspace's pages: "Settings" there means one place.
  const pageSection = usePageNavSection();
  const shownSections = React.useMemo(
    () =>
      pageSection
        ? [
            navSections[0],
            { ...pageSection, collapsible: false },
            ...navSections.slice(1),
          ]
        : navSections,
    [navSections, pageSection]
  );
  const { open } = useSidebar();
  const t = useTranslations("Sidebar");
  const pathname = useWorkspacePathname();
  const newTaskActive = pathname === "/workplace";
  const [inboxCount, setInboxCount] = React.useState(0);

  // Re-read on every navigation (deciding in the inbox or on a task page
  // changes it) and periodically, so new escalations surface while idle.
  React.useEffect(() => {
    // The inbox is a route a person with selected-folder access is refused.
    if (selected) return;
    let cancelled = false;
    const load = () =>
      getInboxCountAction()
        .then((result) => {
          if (cancelled) return;
          if (result.error) {
            console.error("Failed to count inbox items", result.error);
            return;
          }
          setInboxCount(result.data ?? 0);
        })
        .catch((error: unknown) => {
          console.error("Failed to count inbox items", error);
        });
    void load();
    const interval = window.setInterval(load, 30_000);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, [pathname, selected]);

  return (
    <>
      <SidebarHeader>
        <TeamSwitcher workspaces={workspaces} />
        <div className={cn("flex items-center gap-1", !open && "flex-col")}>
          <div className="min-w-0 flex-1">
            <NavSearch sections={navSections} />
          </div>
          {!selected && (
            <>
              {/* Icon only, so its name shows on hover whether the sidebar is
                  expanded or collapsed. */}
              <Tooltip>
                <TooltipTrigger asChild>
                  <SidebarMenuButton
                    asChild
                    isActive={newTaskActive}
                    className={cn(
                      navItemClassName,
                      headerButtonClassName,
                      "w-8 shrink-0 justify-center [&>svg]:text-primary dark:[&>svg]:text-primary"
                    )}
                  >
                    <Link
                      href="/workplace"
                      aria-label={t("newTask")}
                      aria-current={newTaskActive ? "page" : undefined}
                    >
                      <SquarePen />
                    </Link>
                  </SidebarMenuButton>
                </TooltipTrigger>
                <TooltipContent
                  side={open ? "bottom" : "right"}
                  className="flex items-center gap-1.5"
                >
                  {t("newTask")}
                  <Kbd keys={["⌘", "J"]} variant="inverse" />
                </TooltipContent>
              </Tooltip>
            </>
          )}
        </div>
      </SidebarHeader>
      <SidebarNavScroll>
        <NavMain sections={shownSections} counts={{ "/inbox": inboxCount }} />
      </SidebarNavScroll>
      <SidebarGroup className="gap-0 py-1 before:mx-2 before:mb-1 before:block before:border-t before:border-sidebar-border">
        <SidebarBalance />
        <NavHelp />
      </SidebarGroup>
      <AppSidebarFooter />
    </>
  );
}
