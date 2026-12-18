"use client";

import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { ArrowRight } from "lucide-react";
import type { McpServerResponse } from "@/api/client/types.gen";
import type { OpenAPIConnection } from "@/app/w/[workspace]/(main)/connections/types";
import { ConnectionKindBadge } from "@/components/ConnectionKindBadge";
import ConnectionsScene from "@/components/illustrations/ConnectionsScene";
import { PickerRow } from "@/components/ResourcePicker/PickerRow";
import { ResourcePickerList } from "@/components/ResourcePicker/ResourcePicker";
import { MenuSectionLabel } from "@/components/ui/menu-row";
import { ENTITY_ICONS } from "@/lib/entity-icons";
import type { McpInstance } from "@/lib/mcp/resolveMcpRef";

const McpIcon = ENTITY_ICONS.mcp;

/** A connection the agent can be given, of either kind (ADR-0071). */
export type ToolConnection =
  | { id: string; kind: "mcp"; name: string; instance: McpInstance }
  | {
      id: string;
      kind: "openapi";
      name: string;
      connection: OpenAPIConnection;
    };

/** A server's logo on the row tile, or the MCP glyph when it has none. */
function mcpTile(src: string | null | undefined) {
  return {
    iconScale: src ? 0.62 : 0.45,
    icon: src ? (
      // eslint-disable-next-line @next/next/no-img-element
      <img src={src} alt="" className="h-full w-full object-contain" />
    ) : (
      <McpIcon strokeWidth={1.85} />
    ),
  };
}

/**
 * The connections tab of the agent's tools sheet: the workspace's connections
 * of both kinds in one list to tick, then the MCP catalog, where a server is
 * configured before it can be attached — so its row opens the setup instead
 * of ticking.
 */
export function ConnectionsToolsTab({
  query,
  connections,
  servers,
  selectedIds,
  onAdd,
  onRemove,
  onConfigure,
  extractSubtitle,
  extractIconSrc,
  renderAvatar,
  renderExpanded,
  serverIconSrc,
  loading,
  failed,
  onRefresh,
  loadErrors,
}: {
  query: string;
  connections: ToolConnection[];
  servers: McpServerResponse[];
  selectedIds: string[];
  onAdd: (connection: ToolConnection) => void;
  onRemove: (connection: ToolConnection) => void;
  onConfigure: (server: McpServerResponse) => void;
  extractSubtitle: (connection: ToolConnection) => ReactNode;
  extractIconSrc: (connection: ToolConnection) => string | undefined;
  renderAvatar: (connection: ToolConnection) => ReactNode;
  renderExpanded: (connection: ToolConnection) => ReactNode;
  serverIconSrc: (server: McpServerResponse) => string | undefined;
  loading: boolean;
  failed: boolean;
  onRefresh: () => void;
  /** A kind that failed to load while the other listed, said above the list. */
  loadErrors?: ReactNode;
}) {
  const t = useTranslations("AgentsPage.create");
  const needle = query.trim().toLowerCase();
  const catalog = needle
    ? servers.filter((server) =>
        [server.name, server.description].some((text) =>
          text?.toLowerCase().includes(needle)
        )
      )
    : servers;

  return (
    <>
      {!failed && loadErrors && <div className="px-5 pt-2">{loadErrors}</div>}
      <ResourcePickerList
        query={query}
        heading={t("connectionsHeading")}
        items={connections}
        selectedIds={selectedIds}
        onAdd={onAdd}
        onRemove={onRemove}
        extractTitle={(connection) => connection.name || connection.id}
        extractSubtitle={extractSubtitle}
        extractIcon={() => <McpIcon strokeWidth={1.85} />}
        extractIconSrc={extractIconSrc}
        renderAvatar={renderAvatar}
        extractBadge={(connection) => (
          <ConnectionKindBadge kind={connection.kind} />
        )}
        loading={loading}
        failed={failed}
        onRefresh={onRefresh}
        emptyVisual={<ConnectionsScene />}
        emptyTitle={t("noConnections")}
        emptyHint={t("noConnectionsHint")}
        createText={t("addConnection")}
        createHref="/connections"
        inline={catalog.length > 0}
        renderExpanded={renderExpanded}
      />
      {catalog.length > 0 && (
        <div className="mt-3">
          <div className="px-3">
            <MenuSectionLabel>
              {t("availableMcpServers")} ({catalog.length})
            </MenuSectionLabel>
          </div>
          {catalog.map((server) => (
            <PickerRow
              key={server.id}
              {...mcpTile(serverIconSrc(server))}
              title={server.name}
              subtitle={server.description}
              selected={false}
              onToggle={() => onConfigure(server)}
              end={
                <span className="inline-flex shrink-0 items-center gap-1 text-caption text-muted-foreground group-hover:text-foreground">
                  {t("configureMcp")}
                  <ArrowRight className="h-3 w-3" />
                </span>
              }
            />
          ))}
        </div>
      )}
    </>
  );
}
