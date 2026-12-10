"use client";

import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import type { ProjectFileInfo, ProjectResponse } from "@/api/client";
import EmptyState from "@/components/EmptyState";
import { useViewerCapabilities } from "@/components/ViewerCapabilities";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { getProjectAction, listProjectFilesAction } from "@/lib/server-actions";
import { useProjectAccess } from "./components/ProjectAccess";
import ProjectOverviewSkeleton from "./components/ProjectOverviewSkeleton";
import ProjectOverviewView from "./components/ProjectOverviewView";

export default function ProjectOverviewPage() {
  const params = useParams();
  const projectId = params.id as string;

  const t = useTranslations("ProjectOverviewPage");
  const tCommon = useTranslations("Common");
  const [project, setProject] = useState<ProjectResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [files, setFiles] = useState<ProjectFileInfo[]>([]);
  const [filesError, setFilesError] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);
  const { canWrite } = useProjectAccess();
  const { access } = useViewerCapabilities();

  useEffect(() => {
    const load = async () => {
      setLoading(true);
      setLoadError(null);
      setFilesError(null);
      try {
        const [projectRes, filesRes] = await Promise.all([
          getProjectAction(projectId),
          // Files are one card of the page: their failure stays in that card.
          listProjectFilesAction(projectId).catch((err: unknown) => ({
            data: undefined,
            error: err,
          })),
        ]);
        if (projectRes.error || !projectRes.data) {
          setLoadError(apiErrorMessage(projectRes, t("loadFailed")));
        } else {
          setProject(projectRes.data);
        }
        if (filesRes.error) {
          setFilesError(apiErrorMessage(filesRes, t("filesLoadFailed")));
        } else {
          setFiles(
            (filesRes.data as { files?: ProjectFileInfo[] } | undefined)
              ?.files ?? []
          );
        }
      } catch (err) {
        console.error("Failed to load project", err);
        setLoadError(`${t("loadFailed")}: ${formatApiError(err)}`);
      } finally {
        setLoading(false);
      }
    };
    load();
  }, [projectId, t, attempt]);

  if (loading) {
    return <ProjectOverviewSkeleton />;
  }

  if (loadError || !project) {
    return (
      <EmptyState
        variant="error"
        title={t("loadFailed")}
        description={loadError ?? undefined}
        action={{
          label: tCommon("retry"),
          onClick: () => setAttempt((n) => n + 1),
        }}
      />
    );
  }

  return (
    <ProjectOverviewView
      project={project}
      files={files}
      filesError={filesError}
      canWrite={canWrite}
      folderGuest={access === "selected"}
    />
  );
}
