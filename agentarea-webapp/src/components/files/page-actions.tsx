"use client";

import { useTranslations } from "next-intl";
import { Bot, Maximize2 } from "lucide-react";
import { PinButton } from "@/components/SidebarPins/PinButton";
import { Button } from "@/components/ui/button";
import WorkspaceLink from "@/components/WorkspaceLink";
import { pagePin, pageUrl } from "@/lib/sidebarPins";

/** Opens a new task that asks an agent to change the page at `path`. */
export function ChangePageButton({ path }: { path: string }) {
  const t = useTranslations("FilesPage");
  const prompt = t("changePagePrompt", { path });
  return (
    <Button asChild variant="outline" size="xs" className="shrink-0">
      <WorkspaceLink href={`/workplace?prompt=${encodeURIComponent(prompt)}`}>
        <Bot />
        {t("changePage")}
      </WorkspaceLink>
    </Button>
  );
}

/** What a page of the workspace files offers above it, beside the file's own actions. */
export function PageActions({ path }: { path: string }) {
  const t = useTranslations("FilesPage");
  return (
    <>
      <ChangePageButton path={path} />
      <PinButton pin={pagePin(path)} />
      <Button
        asChild
        size="icon"
        variant="ghost"
        className="h-7 w-7 shrink-0 text-muted-foreground"
      >
        <WorkspaceLink
          href={pageUrl(path)}
          aria-label={t("openPage")}
          title={t("openPage")}
        >
          <Maximize2 className="h-4 w-4" />
        </WorkspaceLink>
      </Button>
    </>
  );
}
