"use client";

import { useTranslations } from "next-intl";
import { Play } from "lucide-react";
import { Button } from "@/components/ui/button";
import Link from "@/components/WorkspaceLink";
import { useWorkspacePathname } from "@/hooks/useWorkspaceNavigation";
import TestAgentToggle from "../../shared/TestAgentToggle";
import { useFormSubmittingState } from "../../shared/useFormSubmittingState";

const SETTINGS_PAGES = ["settings", "skills", "tools", "team"];

/**
 * Right-hand controls of the agent header. On the settings / wallet forms it
 * is the "Save changes" submit; everywhere else it is the primary "New task"
 * shortcut (hidden on the new-task page itself, for catalog previews and for
 * an archived agent, which takes no edits and no runs).
 */
export default function AgentHeaderControls({
  agentRef,
  isCatalog = false,
  isArchived = false,
}: {
  agentRef: string;
  isCatalog?: boolean;
  isArchived?: boolean;
}) {
  const pathname = useWorkspacePathname();
  // The agent's settings are split over these pages, all one form.
  const onSettings = SETTINGS_PAGES.some((page) =>
    pathname?.endsWith(`/${page}`)
  );
  const onWallet = pathname?.endsWith("/wallet");
  const onNewTask = pathname?.endsWith("/new-task");
  const tCommon = useTranslations("Common");
  const tAgents = useTranslations("AgentsPage");
  const isSubmitting = useFormSubmittingState(
    onWallet ? "wallet-form" : "agent-form"
  );

  if (isArchived) return null;

  if (onSettings || onWallet) {
    const formId = onWallet ? "wallet-form" : "agent-form";
    return (
      <div className="flex items-center gap-2 py-1">
        {onSettings && <TestAgentToggle />}
        <Button size="xs" type="submit" form={formId} isLoading={isSubmitting}>
          {tCommon("saveChanges")}
        </Button>
      </div>
    );
  }

  if (isCatalog || onNewTask) return null;

  return (
    <div className="flex items-center gap-2 py-1">
      <Button
        asChild
        size="sm"
        className="h-7 gap-1.5 px-3 text-[12.5px] font-semibold"
      >
        <Link href={`/agents/${agentRef}/new-task`}>
          <Play strokeWidth={2} />
          {tAgents("newTask")}
        </Link>
      </Button>
    </div>
  );
}
