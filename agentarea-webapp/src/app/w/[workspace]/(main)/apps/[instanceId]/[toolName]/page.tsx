import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";
import { Bot } from "lucide-react";
import { zGetConnectionV1ConnectionsConnectionIdGetPath } from "@/api/client/zod.gen";
import { AppViews } from "@/components/AppViews";
import ContentBlock from "@/components/ContentBlock";
import EntityMark from "@/components/EntityMark";
import { HtmlPreview } from "@/components/files/html-preview";
import { McpAppWorkspace } from "@/components/McpAppFrame";
import { PinButton } from "@/components/SidebarPins/PinButton";
import { Button } from "@/components/ui/button";
import WorkspaceLink from "@/components/WorkspaceLink";
import { getMCPServer, getMCPServerInstance } from "@/lib/api";
import { readMcpAppUiResource } from "@/lib/apps/mcp/proxy-client";
import {
  mcpAppEntries,
  mcpAppName,
  type McpAppUiResource,
} from "@/lib/apps/mcp/tools";
import { mcpIdentity } from "@/lib/entity-identity";
import { optionalApiData, requireApiData } from "@/lib/server-resource";
import { appPin, appUrl } from "@/lib/sidebarPins";
import { getMCPConnectionTitle } from "../../../connections/utils";

interface Props {
  params: Promise<{ instanceId: string; toolName: string }>;
}

export default async function McpAppPage({ params }: Props) {
  const { instanceId, toolName } = await params;
  const t = await getTranslations("AppsPage");
  const path = zGetConnectionV1ConnectionsConnectionIdGetPath.safeParse({
    connection_id: instanceId,
  });
  if (!path.success) notFound();
  const instance = requireApiData(
    await getMCPServerInstance(path.data.connection_id),
    "MCP connection"
  );
  const decodedToolName = decodeURIComponent(toolName);
  const entries = mcpAppEntries([instance]);
  const app = entries.find(
    (entry) => entry.toolName === toolName || entry.toolName === decodedToolName
  );
  if (!app) notFound();

  // The alert already carries the "could not be loaded" heading; the body
  // says why.
  const [serverSpecResult, resourceResult] = await Promise.all([
    instance.server_spec_id ? getMCPServer(instance.server_spec_id) : null,
    app.requiresInput
      ? null
      : readMcpAppUiResource(app.instanceId, app.resourceUri).then(
          (resource) => ({ resource, error: null }),
          (error: unknown) => ({
            resource: null,
            error: error instanceof Error ? error.message : String(error),
          })
        ),
  ]);
  const resource: McpAppUiResource | null = resourceResult?.resource ?? null;
  const resourceError = resourceResult?.error ?? null;
  const serverSpec =
    serverSpecResult && instance.server_spec_id
      ? optionalApiData(
          serverSpecResult,
          `MCP server ${instance.server_spec_id}`
        )
      : null;
  const connectionTitle = getMCPConnectionTitle(instance, serverSpec);
  const endpointUrl =
    typeof instance.json_spec?.endpoint_url === "string"
      ? instance.json_spec.endpoint_url
      : serverSpec?.remote_url;
  const displayTitle = app.pageVersion
    ? connectionTitle
    : mcpAppName(app, connectionTitle, entries);

  return (
    <ContentBlock
      className="p-0 overflow-hidden"
      subheader={
        app.pageVersion && entries.length > 1 ? (
          <AppViews
            views={entries.map((entry) => ({
              value: entry.toolName,
              label: entry.standalone
                ? t("mainView")
                : entry.title || entry.toolName,
              href: appUrl(entry),
            }))}
            current={app.toolName}
          />
        ) : undefined
      }
      header={{
        breadcrumb: [
          { label: t("title"), href: "/apps" },
          { label: displayTitle },
        ],
        controls: (
          <div className="flex shrink-0 items-center gap-2">
            {app.builtFromFiles && (
              <Button asChild variant="outline" size="xs">
                <WorkspaceLink
                  href={`/workplace?prompt=${encodeURIComponent(
                    t("changeAppPrompt", {
                      name: displayTitle,
                      id: app.instanceId,
                    })
                  )}`}
                  aria-label={t("changeApp")}
                >
                  <Bot />
                  <span className="hidden sm:inline">{t("changeApp")}</span>
                </WorkspaceLink>
              </Button>
            )}
            <Button asChild variant="outline" size="xs">
              <WorkspaceLink
                href={`/connections/${encodeURIComponent(app.instanceId)}`}
                aria-label={`${t("connection")}: ${connectionTitle}`}
              >
                <EntityMark
                  identity={mcpIdentity(instance, serverSpec, endpointUrl)}
                  className="h-3.5 w-3.5 rounded-[3px]"
                />
                <span className="hidden sm:inline">{t("connection")}</span>
              </WorkspaceLink>
            </Button>
            <PinButton pin={appPin(app)} />
          </div>
        ),
      }}
    >
      <div className="flex h-full min-h-0 flex-col">
        {app.requiresInput ? (
          <div className="flex flex-1 items-center justify-center p-6">
            <div className="max-w-lg rounded-lg border border-border bg-muted/20 p-6 text-center">
              <h2 className="font-semibold">{t("needsInput")}</h2>
              <p className="mt-2 text-body text-muted-foreground">
                {t("needsInputDescription")}
              </p>
            </div>
          </div>
        ) : resourceError ? (
          <div className="flex flex-1 items-center justify-center p-6">
            <div
              role="alert"
              className="max-w-lg rounded-lg border border-destructive/40 bg-destructive/5 p-6 text-center"
            >
              <h2 className="font-semibold">{t("resourceError")}</h2>
              <p className="mt-2 text-body text-muted-foreground">
                {resourceError}
              </p>
            </div>
          </div>
        ) : resource && app.pageVersion ? (
          <HtmlPreview
            key={`${app.toolName}@${app.pageVersion}`}
            html={resource.html}
            title={displayTitle}
            app={{ id: app.instanceId, version: app.pageVersion }}
          />
        ) : resource ? (
          <McpAppWorkspace
            instanceId={app.instanceId}
            toolName={app.toolName}
            title={displayTitle}
            resource={resource}
          />
        ) : null}
      </div>
    </ContentBlock>
  );
}
