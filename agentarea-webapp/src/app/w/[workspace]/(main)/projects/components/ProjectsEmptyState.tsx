"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import EmptyState from "@/components/EmptyState";
import ProjectsScene from "@/components/illustrations/ProjectsScene";
import CreateProjectDialog from "./CreateProjectDialog";

/** No projects yet: what one is for, and the way to make it. */
export function ProjectsEmptyState({ canCreate }: { canCreate: boolean }) {
  const t = useTranslations("ProjectsPage.empty");
  const [creating, setCreating] = useState(false);

  return (
    <>
      <EmptyState
        title={t("title")}
        visual={<ProjectsScene />}
        description={t("description")}
        hints={[
          { text: t("hintAgents") },
          { text: t("hintSkills") },
          { text: t("hintFiles") },
        ]}
        action={
          canCreate
            ? { label: t("action"), onClick: () => setCreating(true) }
            : undefined
        }
      />
      <CreateProjectDialog open={creating} onOpenChange={setCreating} />
    </>
  );
}
