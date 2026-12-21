"use client";

import { useMemo } from "react";
import {
  SidebarContent,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import { Skeleton } from "@/components/ui/skeleton";
import Link from "@/components/WorkspaceLink";
import { useWorkspacePathname } from "@/hooks/useWorkspaceNavigation";
import { activeNavUrl } from "@/lib/nav-active";
import { cn } from "@/lib/utils";
import { usePageNavSection, type PageNavItem } from "../PageNavSection";
import { AppSidebarFooter } from "./AppSidebarFooter";
import { navItemClassName } from "./NavMain";
import { SidebarBackHeader } from "./SidebarBackHeader";

const SKELETON_ROWS = 6;

/**
 * The sidebar of a page that brings its own pages (an agent): those pages in
 * place of the workspace's, and the way back to the list it came from.
 */
export function PageSidebarContent({
  backHref,
  backLabel,
}: {
  backHref: string;
  backLabel: string;
}) {
  const section = usePageNavSection();
  const pathname = useWorkspacePathname();
  const activeUrl = useMemo(
    () =>
      section
        ? activeNavUrl(
            pathname,
            section.groups.flatMap((group) =>
              group.items.filter((item) => !item.soon).map((item) => item.url)
            )
          )
        : null,
    [pathname, section]
  );

  return (
    <>
      <SidebarBackHeader
        href={backHref}
        title={section?.label ?? null}
        mark={section?.mark}
        backLabel={backLabel}
      />
      <SidebarContent>
        {section ? (
          section.groups.map((group, index) => (
            <SidebarGroup key={group.label ?? index}>
              {group.label && (
                <SidebarGroupLabel>{group.label}</SidebarGroupLabel>
              )}
              <SidebarMenu>
                {group.items.map((item) => (
                  <PageNavRow
                    key={item.url}
                    item={item}
                    active={item.url === activeUrl}
                  />
                ))}
              </SidebarMenu>
            </SidebarGroup>
          ))
        ) : (
          <SidebarGroup>
            <SidebarMenu>
              {Array.from({ length: SKELETON_ROWS }, (_, i) => (
                <SidebarMenuItem key={i}>
                  {/* Fixed widths: a random one differs between server and
                      browser and breaks hydration. */}
                  <div className="flex h-8 items-center gap-2 px-2">
                    <Skeleton className="size-4 rounded-md" />
                    <Skeleton className="h-4 w-24" />
                  </div>
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </SidebarGroup>
        )}
      </SidebarContent>
      <AppSidebarFooter />
    </>
  );
}

function PageNavRow({ item, active }: { item: PageNavItem; active: boolean }) {
  if (item.soon) {
    return (
      <SidebarMenuItem>
        <SidebarMenuButton
          aria-disabled="true"
          tooltip={`${item.title} · ${item.soon}`}
          className={cn(
            navItemClassName,
            "cursor-default opacity-50 hover:bg-transparent active:bg-transparent"
          )}
        >
          <item.icon />
          <span>{item.title}</span>
          <span className="ml-auto text-[11px] text-muted-foreground">
            {item.soon}
          </span>
        </SidebarMenuButton>
      </SidebarMenuItem>
    );
  }
  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        asChild
        isActive={active}
        tooltip={item.title}
        className={navItemClassName}
      >
        <Link href={item.url}>
          <item.icon />
          <span>{item.title}</span>
        </Link>
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
}
