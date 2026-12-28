"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import { usePathname, useRouter } from "next/navigation";
import { Check, ChevronsUpDown, Layers, Plus } from "lucide-react";
import CreateWorkspaceDialog from "@/components/CreateWorkspaceDialog";
import {
  DropdownMenu,
  DropdownMenuContent,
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
import { WorkspaceIcon } from "@/components/WorkspaceIcon";
import { resetCurrencyCache } from "@/hooks/useCurrency";
import { useWorkspaceSlug } from "@/hooks/useWorkspaceNavigation";
import {
  ALL_WORKSPACES_PATH,
  workspacePath,
  workspaceSection,
} from "@/lib/workspace-routes";
import type { Workspace } from "@/lib/workspaces";

const workspaceMenuItemClassName =
  "cursor-pointer gap-2 p-2 focus:bg-sidebar-accent focus:text-sidebar-accent-foreground";

export function TeamSwitcher({ workspaces }: { workspaces: Workspace[] }) {
  const { isMobile } = useSidebar();
  const router = useRouter();
  const pathname = usePathname();
  const tAll = useTranslations("AllWorkspacesPage");
  const activeSlug = useWorkspaceSlug();
  const [createOpen, setCreateOpen] = React.useState(false);

  const active =
    workspaces.find((workspace) => workspace.slug === activeSlug) ?? null;

  // The ids below the section belong to the workspace being left.
  const switchTo = (slug: string) => {
    if (slug === activeSlug) return;
    // A different workspace can bill in a different currency. Navigating to
    // /w/{slug}/... remounts the routed subtree, but useCurrency's cache is a
    // module-level singleton that outlives any single component's lifetime —
    // without this, a freshly mounted instance would still read the previous
    // workspace's cached currency.
    resetCurrencyCache();
    router.push(workspacePath(slug, workspaceSection(pathname)));
  };

  // Before the first /v1/workspaces response there is nothing to switch
  // between; rendering a nameless button would just flash empty chrome.
  if (!active) {
    return null;
  }

  return (
    <>
      <SidebarMenu>
        <SidebarMenuItem>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <SidebarMenuButton
                size="lg"
                className="data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground transition-colors duration-200 hover:bg-muted"
              >
                <div className="flex aspect-square size-8 items-center justify-center bg-transparent">
                  <WorkspaceIcon workspace={active} size={32} />
                </div>
                <span className="flex-1 truncate text-left text-body font-semibold tracking-tight text-foreground">
                  {active.name}
                </span>
                <ChevronsUpDown className="ml-auto text-muted-foreground" />
              </SidebarMenuButton>
            </DropdownMenuTrigger>
            <DropdownMenuContent
              className="w-(--radix-dropdown-menu-trigger-width) min-w-56 rounded-lg"
              align="start"
              side={isMobile ? "bottom" : "right"}
              sideOffset={4}
            >
              <DropdownMenuLabel className="text-caption text-muted-foreground">
                Workspaces
              </DropdownMenuLabel>
              {workspaces.map((workspace) => (
                <DropdownMenuItem
                  key={workspace.id}
                  onClick={() => switchTo(workspace.slug)}
                  className={workspaceMenuItemClassName}
                >
                  <div className="flex size-6 items-center justify-center">
                    <WorkspaceIcon workspace={workspace} size={24} />
                  </div>
                  <span className="flex-1 truncate">{workspace.name}</span>
                  {workspace.slug === activeSlug && (
                    <Check className="size-4 text-muted-foreground" />
                  )}
                </DropdownMenuItem>
              ))}
              <DropdownMenuItem
                onSelect={() => router.push(ALL_WORKSPACES_PATH)}
                className="gap-2 p-2 cursor-pointer"
              >
                <div className="flex size-6 items-center justify-center">
                  <Layers className="size-4 text-muted-foreground" />
                </div>
                <span className="flex-1 truncate">{tAll("title")}</span>
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                onSelect={() => setCreateOpen(true)}
                className={workspaceMenuItemClassName}
              >
                <div className="flex size-6 items-center justify-center rounded-md border bg-muted">
                  <Plus className="size-4 text-muted-foreground" />
                </div>
                <span className="text-body font-medium">{tAll("create")}</span>
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </SidebarMenuItem>
      </SidebarMenu>

      <CreateWorkspaceDialog open={createOpen} onOpenChange={setCreateOpen} />
    </>
  );
}
