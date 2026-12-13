import { cache } from "react";
import type { McpServerInstanceResponse } from "@/api/client/types.gen";
import { getConnection, getMCPServer } from "@/lib/api";
import { optionalApiData, requireApiData } from "@/lib/server-resource";

/**
 * Request-memoized connection fetch, whatever its kind (ADR-0071): the layout
 * (header, tab counts) and the tab page both read it, and React `cache` makes
 * that one request. A missing connection is a 404 page; a failed load goes to
 * the error boundary.
 */
export const getConnectionCached = cache(async (id: string) =>
  requireApiData(await getConnection(id), "connection")
);

/** The catalog server the instance was made from, or null when it has none left. */
export async function loadServerSpec(instance: McpServerInstanceResponse) {
  if (!instance.server_spec_id) return null;
  return optionalApiData(
    await getMCPServer(instance.server_spec_id),
    `MCP server ${instance.server_spec_id}`
  );
}
