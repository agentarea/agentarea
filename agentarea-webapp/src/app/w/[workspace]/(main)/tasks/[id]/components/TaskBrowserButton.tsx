"use client";

import { useTranslations } from "next-intl";
import { Globe } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useWorkspacePathname } from "@/hooks/useWorkspaceNavigation";
import { useTaskContext } from "../TaskContext";
import { useTaskSide } from "../useTaskSide";

/** Opens the agent's browser beside the conversation, for an agent that has one. */
export function TaskBrowserButton() {
  const t = useTranslations("TaskBrowser");
  const { task, browserId } = useTaskContext();
  const [side, setSide] = useTaskSide();
  const pathname = useWorkspacePathname();
  if (!task || !browserId || pathname !== `/tasks/${task.id}`) return null;
  const open = side === "browser";
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      aria-pressed={open}
      aria-label={t("title")}
      onClick={() => setSide(open ? null : "browser")}
    >
      <Globe />
      <span className="hidden sm:inline">{t("title")}</span>
    </Button>
  );
}
