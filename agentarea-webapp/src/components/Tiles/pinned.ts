import "server-only";
import type { SidebarPin } from "@/api/client/types.gen";
import { readMcpInstance } from "@/app/w/[workspace]/(main)/connections/connection-item";
import { getMcpConnections, getPins } from "@/lib/api-dashboard";
import { formatApiError } from "@/lib/api-errors";
import { mcpAppEntries, type McpAppEntry } from "@/lib/apps/mcp/tools";

export type Pinned = {
  mine: SidebarPin[];
  shared: SidebarPin[];
  /** The apps the caller may open: what is pinned of others is not shown. */
  apps: McpAppEntry[];
};

/** What is pinned in a workspace, the request's own when it is not named. */
export async function readPinned(workspace?: string): Promise<Pinned> {
  const [mine, shared, connections] = await Promise.all([
    getPins("mine", workspace),
    getPins("shared", workspace),
    getMcpConnections(workspace),
  ]);
  if (!mine.data || !shared.data || !connections.data) {
    throw new Error(
      formatApiError(mine.error ?? shared.error ?? connections.error)
    );
  }
  return {
    mine: mine.data.pins,
    shared: shared.data.pins,
    apps: mcpAppEntries(
      connections.data.items.flatMap((item) => readMcpInstance(item) ?? [])
    ),
  };
}
