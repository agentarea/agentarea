import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";
import { AppWindow } from "lucide-react";
import { zGetProjectAppV1ProjectsProjectIdAppsInstanceIdGetPath } from "@/api/client/zod.gen";
import EmptyState from "@/components/EmptyState";
import { McpAppWorkspace } from "@/components/McpAppFrame";
import { getFolderApp } from "@/lib/api";
import { readMcpAppUiResource } from "@/lib/apps/mcp/proxy-client";
import { mcpAppEntries } from "@/lib/apps/mcp/tools";
import { requireApiData } from "@/lib/server-resource";

export const metadata: Metadata = {
  title: "Folder app",
};

interface Props {
  params: Promise<{ id: string; instanceId: string }>;
  searchParams: Promise<{ tool?: string }>;
}

/**
 * An app shared into the folder, opened through the folder: a folder guest
 * reaches it here, not through the workspace's connection pages. `?tool=`
 * picks one of the connection's apps; without it the first that starts
 * without input opens.
 */
export default async function FolderAppPage({ params, searchParams }: Props) {
  const [{ id, instanceId }, { tool }] = await Promise.all([
    params,
    searchParams,
  ]);
  const t = await getTranslations("AppsPage");
  const path = zGetProjectAppV1ProjectsProjectIdAppsInstanceIdGetPath.safeParse(
    { project_id: id, instance_id: instanceId }
  );
  if (!path.success) notFound();
  const app = requireApiData(
    await getFolderApp(path.data.project_id, path.data.instance_id),
    "folder app"
  );
  const entries = mcpAppEntries([app]);
  const entry = tool
    ? entries.find((candidate) => candidate.toolName === tool)
    : (entries.find((candidate) => !candidate.requiresInput) ?? entries[0]);
  if (tool && !entry) notFound();
  if (!entry) {
    return (
      <EmptyState
        icons={[AppWindow]}
        title={t("folderAppEmptyTitle")}
        description={t("folderAppEmptyDescription")}
      />
    );
  }

  const resource = entry.requiresInput
    ? null
    : await readMcpAppUiResource(entry.instanceId, entry.resourceUri).then(
        (resource) => ({ resource, error: null }),
        (error: unknown) => ({
          resource: null,
          error: error instanceof Error ? error.message : String(error),
        })
      );
  const title = entry.title || entry.toolName;

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="shrink-0 border-b border-border/70 bg-muted/20 px-4 py-3">
        <h2 className="truncate text-base font-semibold">{title}</h2>
        <p className="mt-1 truncate text-xs text-muted-foreground">
          {app.access === "read_only"
            ? `${app.name} · ${t("readOnlyNotice")}`
            : app.name}
        </p>
      </div>
      {entry.requiresInput ? (
        <div className="flex flex-1 items-center justify-center p-6">
          <div className="max-w-lg rounded-lg border border-border bg-muted/20 p-6 text-center">
            <h2 className="font-semibold">{t("needsInput")}</h2>
            <p className="mt-2 text-sm text-muted-foreground">
              {t("needsInputDescription")}
            </p>
          </div>
        </div>
      ) : resource?.error ? (
        <div className="flex flex-1 items-center justify-center p-6">
          <div
            role="alert"
            className="max-w-lg rounded-lg border border-destructive/40 bg-destructive/5 p-6 text-center"
          >
            <h2 className="font-semibold">{t("resourceError")}</h2>
            <p className="mt-2 text-sm text-muted-foreground">
              {resource.error}
            </p>
          </div>
        </div>
      ) : resource?.resource ? (
        <McpAppWorkspace
          instanceId={entry.instanceId}
          projectId={path.data.project_id}
          toolName={entry.toolName}
          title={title}
          resource={resource.resource}
        />
      ) : null}
    </div>
  );
}
