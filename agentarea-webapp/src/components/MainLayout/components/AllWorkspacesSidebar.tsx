"use client";

import { useTranslations } from "next-intl";
import { usePathname } from "next/navigation";
import { ClipboardList, Inbox, Layers, LayoutGrid } from "lucide-react";
import {
  SidebarGroup,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar";
import { WorkspaceIcon } from "@/components/WorkspaceIcon";
import Link from "@/components/WorkspaceLink";
import { ALL_WORKSPACES_PATH } from "@/lib/workspace-routes";
import type { Workspace } from "@/lib/workspaces";
import { AppSidebarFooter } from "./AppSidebarFooter";
import { navItemClassName, NavMain } from "./NavMain";
import { SidebarNavScroll } from "./SidebarNavScroll";

const sections = [
  {
    collapsible: false,
    items: [
      {
        title: "Overview",
        titleKey: "overview",
        url: `${ALL_WORKSPACES_PATH}/overview`,
        icon: LayoutGrid,
      },
      {
        title: "Inbox",
        titleKey: "inbox",
        url: `${ALL_WORKSPACES_PATH}/inbox`,
        icon: Inbox,
      },
      {
        title: "Tasks",
        titleKey: "tasks",
        url: `${ALL_WORKSPACES_PATH}/tasks`,
        icon: ClipboardList,
      },
    ],
  },
];

/**
 * The sidebar of the pages that read every workspace: what they show, then
 * each workspace, whose summary opens here without leaving them.
 */
export function AllWorkspacesSidebarContent({
  workspaces,
}: {
  workspaces: Workspace[];
}) {
  const t = useTranslations("Sidebar");
  const { open } = useSidebar();
  const pathname = usePathname();

  return (
    <>
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size="lg" asChild>
              <Link href={`${ALL_WORKSPACES_PATH}/overview`}>
                <div className="flex aspect-square size-8 items-center justify-center">
                  <Layers className="size-5 text-zinc-500 dark:text-zinc-400" />
                </div>
                <span className="flex-1 truncate text-left text-sm font-semibold leading-tight tracking-tight text-zinc-900 dark:text-zinc-100">
                  {t("allWorkspaces")}
                </span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarNavScroll>
        <NavMain sections={sections} />
        <SidebarGroup>
          {open && <SidebarGroupLabel>{t("workspaces")}</SidebarGroupLabel>}
          <SidebarMenu>
            {workspaces.map((workspace) => {
              const href = `${ALL_WORKSPACES_PATH}/workspaces/${encodeURIComponent(workspace.slug)}`;
              return (
                <SidebarMenuItem key={workspace.id}>
                  <SidebarMenuButton
                    asChild
                    tooltip={workspace.name}
                    isActive={pathname === href}
                    className={navItemClassName}
                  >
                    <Link href={href}>
                      <WorkspaceIcon workspace={workspace} size={20} />
                      <span className="truncate">{workspace.name}</span>
                    </Link>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              );
            })}
          </SidebarMenu>
        </SidebarGroup>
      </SidebarNavScroll>
      <AppSidebarFooter />
    </>
  );
}
