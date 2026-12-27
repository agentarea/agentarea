"use client";

import { useTranslations } from "next-intl";
import type { ProjectFileInfo, ProjectResponse } from "@/api/client";
import { OverviewHero } from "@/components/Overview/OverviewHero";
import { Badge } from "@/components/ui/badge";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import { deterministicHue } from "@/lib/avatar-hue";
import { ENTITY_ICONS } from "@/lib/entity-icons";
import ProjectBoard from "./ProjectBoard";
import ProjectFilesCard from "./ProjectFilesCard";
import ProjectKeyDocsCard from "./ProjectKeyDocsCard";
import ProjectWork from "./ProjectWork";

const ProjectIcon = ENTITY_ICONS.project;

/**
 * A folder's overview: its board, what its agents do, what changed and the
 * pages to read first.
 * How it is set up lives on its Settings tab.
 */
export default function ProjectOverviewView({
  project,
  files,
  filesError,
  canWrite,
  folderGuest,
}: {
  project: ProjectResponse;
  files: ProjectFileInfo[];
  filesError: string | null;
  canWrite: boolean;
  /** Reaches the workspace by folders only: sees the apps shared with them. */
  folderGuest: boolean;
}) {
  const t = useTranslations("ProjectOverviewPage");
  const appAccess = new Map(
    (project.mcp_instances ?? []).map((ref) => [ref.id, ref.access ?? "none"])
  );

  return (
    // The hero stays put; only the body below it scrolls, as on the agent page.
    <div className="font-sans md:flex md:h-full md:min-h-0 md:flex-col md:overflow-hidden">
      <OverviewHero
        mark={
          <EntityAvatar
            size={34}
            rounded={9}
            hue={deterministicHue(project.id)}
            icon={<ProjectIcon strokeWidth={1.85} />}
            className="mt-0.5"
            aria-hidden
          />
        }
        title={project.name}
        status={
          project.parent_project_id ? (
            <Badge
              size="sm"
              variant="outline"
              className="h-5 border-transparent bg-secondary/50 px-1.5 font-normal text-muted-foreground"
            >
              {t("subProject")}
            </Badge>
          ) : undefined
        }
        description={project.description}
        showMoreLabel={t("showMore")}
        showLessLabel={t("showLess")}
      />

      <div className="w-full bg-background px-4 pb-11 pt-[18px] md:min-h-0 md:flex-1 md:overflow-y-auto md:overscroll-contain">
        <div className="flex flex-col gap-4">
          <ProjectBoard
            projectId={project.id}
            instanceIds={(project.mcp_instances ?? [])
              .filter((ref) => !folderGuest || appAccess.get(ref.id) !== "none")
              .map((ref) => ref.id)}
          />

          <ProjectWork agents={project.agents ?? []} />

          <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
            <ProjectFilesCard
              projectId={project.id}
              files={files}
              error={filesError}
              canUpload={canWrite}
            />
            <ProjectKeyDocsCard
              projectId={project.id}
              paths={files.map((file) => file.path)}
              instructions={project.instructions?.trim() || null}
            />
          </div>
        </div>
      </div>
    </div>
  );
}
