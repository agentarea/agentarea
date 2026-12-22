"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { Globe } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useWorkspacePathname } from "@/hooks/useWorkspaceNavigation";
import { findRunningBrowser } from "@/lib/task-browser-client";
import { browserTab, readSideTab } from "@/lib/task-side";
import { useTaskContext } from "../TaskContext";

/** Opens the task's browsers beside the conversation, the running one first. */
export function TaskBrowserButton() {
  const t = useTranslations("TaskBrowser");
  const { task, browsers, side } = useTaskContext();
  const [looking, setLooking] = useState(false);
  const pathname = useWorkspacePathname();
  if (!task || browsers.length === 0 || pathname !== `/tasks/${task.id}`) {
    return null;
  }
  const { active } = side.tabs;
  const shown = active !== null && readSideTab(active)?.kind === "browser";
  const toggle = async () => {
    if (shown) return side.hide();
    const ids = browsers.map((browser) => browser.connectionId);
    setLooking(true);
    const first = (await findRunningBrowser(task.id, ids)) ?? ids[0];
    setLooking(false);
    side.open(...[first, ...ids.filter((id) => id !== first)].map(browserTab));
  };
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      aria-pressed={shown}
      aria-label={t("title")}
      disabled={looking}
      onClick={toggle}
    >
      <Globe />
      <span className="hidden sm:inline">{t("title")}</span>
    </Button>
  );
}
