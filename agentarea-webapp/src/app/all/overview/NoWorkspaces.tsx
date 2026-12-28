"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import CreateWorkspaceDialog from "@/components/CreateWorkspaceDialog";
import EmptyState from "@/components/EmptyState";

/** Someone in no workspace: every one they had is archived, or they left them all. */
export function NoWorkspaces() {
  const t = useTranslations("AllWorkspacesPage");
  const [creating, setCreating] = useState(false);
  return (
    <>
      <EmptyState
        title={t("overviewEmpty")}
        description={t("overviewEmptyDescription")}
        iconsType="tasks"
        action={{ label: t("create"), onClick: () => setCreating(true) }}
      />
      <CreateWorkspaceDialog open={creating} onOpenChange={setCreating} />
    </>
  );
}
