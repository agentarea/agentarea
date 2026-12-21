"use client";

import type { ReactNode } from "react";
import { ArrowLeft } from "lucide-react";
import {
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import { Skeleton } from "@/components/ui/skeleton";
import Link from "@/components/WorkspaceLink";

/**
 * Head of a sidebar that replaces the main one: what is open, and the way
 * back. A null title is still loading. With a `mark` (the open thing's
 * picture) the arrow moves down beside the way back.
 */
export function SidebarBackHeader({
  href,
  title,
  mark,
  backLabel,
}: {
  href: string;
  title: string | null;
  mark?: ReactNode;
  backLabel: string;
}) {
  return (
    <SidebarHeader>
      <SidebarMenu>
        <SidebarMenuItem>
          <SidebarMenuButton asChild size="lg" tooltip={backLabel}>
            <Link href={href} className="flex items-center gap-2">
              {mark ?? (
                <div className="flex aspect-square size-8 items-center justify-center rounded-lg bg-zinc-100 dark:bg-zinc-800">
                  <ArrowLeft className="size-4" />
                </div>
              )}
              <div className="grid flex-1 text-left text-sm leading-tight">
                {title === null ? (
                  <Skeleton className="h-4 w-24" />
                ) : (
                  <span className="truncate font-semibold">{title}</span>
                )}
                <span className="flex items-center gap-0.5 truncate text-[10px] text-muted-foreground">
                  {mark && <ArrowLeft className="size-3 shrink-0" />}
                  {backLabel}
                </span>
              </div>
            </Link>
          </SidebarMenuButton>
        </SidebarMenuItem>
      </SidebarMenu>
    </SidebarHeader>
  );
}
