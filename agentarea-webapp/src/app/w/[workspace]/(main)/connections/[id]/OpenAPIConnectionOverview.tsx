"use client";

import { useTranslations } from "next-intl";
import { ExternalLink, FileJson, Globe } from "lucide-react";
import { CardField, HeroMeta } from "@/components/Overview/OverviewCard";
import { OverviewHero } from "@/components/Overview/OverviewHero";
import { CopyableText } from "@/components/ui/copyable-text";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { getOpenApiConnectionDisplayStatus } from "@/lib/status";
import { useClientApiUrl } from "@/lib/use-client-api-url";
import { OpenAPIConnectionMark } from "../components/MCPCard";
import { getOpenApiConnectionState } from "../state";
import type { OpenAPIConnection } from "../types";
import ConnectionOverviewBody, {
  LastCallMeta,
  type ConnectionUse,
} from "./ConnectionOverviewBody";

function hostOf(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url.replace(/^https?:\/\//, "").split("/")[0];
  }
}

const externalLinkClass =
  "font-medium text-muted-foreground underline-offset-2 hover:underline";

export default function OpenAPIConnectionOverview({
  connection,
  use,
}: {
  connection: OpenAPIConnection;
  use: ConnectionUse;
}) {
  const t = useTranslations("MCPServersPage.openapiDetail");
  const tDetail = useTranslations("MCPServersPage.instanceDetail");
  const tState = useTranslations("MCPServersPage.state");
  const apiBaseUrl = useClientApiUrl();
  // The address every connection answers MCP at; a platform-managed one has none.
  const connectUrl =
    connection.managed_by === "platform"
      ? null
      : `${apiBaseUrl}/v1/mcp/${connection.id}/mcp`;

  const toolCount = connection.available_tools.length;

  // The same verdict the connections list shows, so the two never disagree.
  const connectionState = getOpenApiConnectionState(
    getOpenApiConnectionDisplayStatus(connection.status, toolCount),
    toolCount,
    connection.last_dispatch
  );

  return (
    <div className="font-sans md:flex md:h-full md:min-h-0 md:flex-col md:overflow-hidden">
      <OverviewHero
        mark={
          <OpenAPIConnectionMark
            connection={connection}
            className="mt-0.5 h-[34px] w-[34px] rounded-[5px] text-meta"
          />
        }
        title={connection.name}
        status={
          <StatusIndicator
            kind={connectionState.kind}
            className="whitespace-nowrap text-control font-medium"
          >
            {tState(connectionState.key)}
          </StatusIndicator>
        }
        description={connection.description}
        showMoreLabel={tDetail("showMore")}
        showLessLabel={tDetail("showLess")}
        meta={
          <>
            <LastCallMeta lastDispatch={connection.last_dispatch} />
            <HeroMeta icon={<FileJson />}>OpenAPI</HeroMeta>
            {connection.base_url && (
              <HeroMeta icon={<Globe />}>
                {hostOf(connection.base_url)}
              </HeroMeta>
            )}
            {connection.spec_url && (
              <HeroMeta icon={<ExternalLink />}>
                <a
                  href={connection.spec_url}
                  target="_blank"
                  rel="noopener noreferrer"
                  className={externalLinkClass}
                >
                  {t("specLink")}
                </a>
              </HeroMeta>
            )}
          </>
        }
      />

      <ConnectionOverviewBody
        connection={connection}
        state={connectionState}
        tools={connection.available_tools}
        use={use}
        technical={
          <>
            {connectUrl && (
              <CardField label={tDetail("connection.connectUrl")}>
                <CopyableText text={connectUrl} />
                <p className="note">{tDetail("connection.connectUrlHint")}</p>
              </CardField>
            )}
            <CardField label={t("baseUrl")}>
              {connection.base_url ? (
                <CopyableText text={connection.base_url} />
              ) : (
                <p className="text-compact text-muted-foreground">
                  {t("baseUrlByPlatform")}
                </p>
              )}
            </CardField>
            <CardField label={t("specUrl")}>
              {connection.spec_url ? (
                <CopyableText text={connection.spec_url} />
              ) : (
                <p className="text-compact text-muted-foreground">
                  {t("specPasted")}
                </p>
              )}
            </CardField>
          </>
        }
      />
    </div>
  );
}
