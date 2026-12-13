import { getTranslations } from "next-intl/server";
import {
  getConnection,
  listAllTools,
  listClientPlatformToolsets,
} from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { readOpenApiConnection } from "../../../connections/connection-item";
import {
  clientConnections,
  type ClientConnection,
} from "../../clientConnections";
import { getClientCached } from "../clientData";
import type { ConnectionToolsResult } from "../ToolSelection";
import ClientToolsView from "./ClientToolsView";

export default async function ClientToolsPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const t = await getTranslations("ClientsPage.tools");
  const client = await getClientCached(id);
  const connections = clientConnections(client);

  // The tools each connection last stored, without dialing it again: an MCP
  // server's as it reported them, an API connection's from its spec.
  const toolsOf = async (
    connection: ClientConnection
  ): Promise<ConnectionToolsResult> => {
    if (connection.kind === "mcp") {
      const result = await listAllTools({
        include: "mcp",
        mcpInstanceId: connection.id,
      });
      return result.data
        ? {
            tools: result.data.map((tool) => ({
              name: tool.name,
              description: tool.description,
            })),
          }
        : { error: apiErrorMessage(result, t("mcpToolsFailed")) };
    }
    const result = await getConnection(connection.id);
    // One unreadable record is its own card's error, not the page's.
    const read = result.data ? readOpenApiConnection(result.data) : null;
    return read
      ? {
          tools: read.available_tools.map((tool) => ({
            name: tool.name,
            description: tool.description,
          })),
        }
      : { error: apiErrorMessage(result, t("mcpToolsFailed")) };
  };

  const [catalog, ...tools] = await Promise.all([
    listClientPlatformToolsets(),
    ...connections.map(toolsOf),
  ]);
  const connectionTools: Record<string, ConnectionToolsResult> =
    Object.fromEntries(
      connections.map((connection, i) => [connection.id, tools[i]])
    );

  return (
    <ClientToolsView
      client={client}
      platformCatalog={catalog.data ?? null}
      catalogError={
        catalog.data ? null : apiErrorMessage(catalog, t("catalogFailed"))
      }
      connectionTools={connectionTools}
    />
  );
}
