import { cache } from "react";
import {
  listAgents,
  listConnections,
  listMCPServerSpecs,
  listProjects,
} from "@/lib/api";
import { fromCatalogItem } from "@/lib/catalog-connections";
import { splitByKind } from "../connection-item";
import type { MCPServer } from "../types";
import { buildConnectionUsage, type ConnectionUsage } from "../usage";

/**
 * Request-memoized connections fetch. Both the filter counts in the toolbar
 * and the listing read through this, so the lists are fetched once per
 * request (React `cache` dedupes within a single render).
 */
export const getConnectionsCached = cache(async () => {
  // Connections of both kinds, agents and folders in parallel. Agents are
  // fetched once and inverted locally into per-connection usage — the
  // per-instance consumers endpoint scans every agent, so calling it per row
  // would be a full scan per connection.
  const [connectionsResponse, agentsResponse, projectsResponse] =
    await Promise.all([listConnections(), listAgents(), listProjects()]);

  const items = connectionsResponse.data ?? [];
  // A record that does not fit its kind is named, not fatal to the list.
  const { instances, openApiConnections, unreadable } = splitByKind(items);
  // What the caller may do with each connection, whatever its kind.
  const rights = Object.fromEntries(
    items.map((item) => [
      item.id,
      { canEdit: item.can_edit, canManage: item.can_manage },
    ])
  );

  // Exactly the specs these instances use: the paged spec list would leave out
  // any whose spec is not on its first page, and with it their icon.
  const specsResponse = connectionsResponse.error
    ? null
    : await listMCPServerSpecs(
        instances.map((instance) => instance.server_spec_id)
      );

  // Without the agents or the folders there is no usage to show: no row may
  // read "unused".
  const usage: Record<string, ConnectionUsage> =
    agentsResponse.error ||
    !agentsResponse.data ||
    projectsResponse.error ||
    !projectsResponse.data
      ? {}
      : buildConnectionUsage(
          agentsResponse.data,
          [
            ...instances.map((instance) => ({
              id: instance.id,
              name: instance.name,
              kind: "mcp" as const,
            })),
            ...openApiConnections.map((connection) => ({
              id: connection.id,
              name: connection.name,
              kind: "openapi" as const,
            })),
          ],
          projectsResponse.data
        );

  return {
    connectionsResponse,
    agentsResponse,
    specsResponse,
    instances,
    openApiConnections,
    unreadable,
    rights,
    usage,
  };
});

/**
 * The cached connections, narrowed to those made from one catalog item when
 * `source` names one.
 */
export async function getConnectionsFrom(source: string | null) {
  const connections = await getConnectionsCached();
  if (!source) return connections;
  const narrowed = fromCatalogItem(
    source,
    connections.instances,
    (connections.specsResponse?.data ?? []) as MCPServer[],
    connections.openApiConnections
  );
  return { ...connections, ...narrowed };
}
