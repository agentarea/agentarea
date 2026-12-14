import type { ConnectionResponse } from "@/api/client/types.gen";
import {
  zMcpServerInstanceResponse,
  zOpenApiConnectionResponse,
} from "@/api/client/zod.gen";
import { openApiIdentity, type EntityIdentity } from "@/lib/entity-identity";
import {
  mcpRefIdentity,
  type McpInstance,
  type McpServer,
} from "@/lib/mcp/resolveMcpRef";
import type { MCPInstance, OpenAPIConnection } from "./types";

/**
 * A connection of either kind (ADR-0071) carries its own fields at the top and
 * its kind's under `mcp` or `openapi`. The screens of each kind read the
 * kind's whole record, so these put the two back together and check the
 * result against the kind's generated schema. Asking for the other kind is a
 * bug, never a guess.
 */
function ownFields(item: ConnectionResponse) {
  return {
    id: item.id,
    name: item.name,
    description: item.description,
    auth_config_id: item.auth_config_id,
    managed_by: item.managed_by,
    cost: item.cost,
    last_dispatch: item.last_dispatch,
    personal: item.personal,
    is_owner: item.is_owner,
    created_at: item.created_at,
    updated_at: item.updated_at,
  };
}

/** An `mcp` connection's MCP server record, or null when it does not fit the schema. */
export function readMcpInstance(item: ConnectionResponse): MCPInstance | null {
  if (item.kind !== "mcp" || !item.mcp) return null;
  const parsed = zMcpServerInstanceResponse.safeParse({
    ...item.mcp,
    ...ownFields(item),
  });
  // The kind's schema has no account: it is the connection's own field.
  return parsed.success ? { ...parsed.data, account: item.account } : null;
}

/**
 * An `openapi` connection's record, with its rights, or null when it does
 * not fit the schema. A stored tool without a schema takes no arguments, as
 * the API renders it now.
 */
export function readOpenApiConnection(
  item: ConnectionResponse
): OpenAPIConnection | null {
  if (item.kind !== "openapi" || !item.openapi) return null;
  const tools = item.openapi.available_tools;
  const parsed = zOpenApiConnectionResponse.safeParse({
    ...item.openapi,
    available_tools: Array.isArray(tools)
      ? tools.map((tool: unknown) =>
          tool &&
          typeof tool === "object" &&
          "inputSchema" in tool &&
          tool.inputSchema == null
            ? { ...tool, inputSchema: { type: "object", properties: {} } }
            : tool
        )
      : tools,
    ...ownFields(item),
    can_edit: item.can_edit,
    can_manage: item.can_manage,
  });
  return parsed.success ? { ...parsed.data, account: item.account } : null;
}

/**
 * The MCP server record of an `mcp` connection, for a page about that one
 * connection: one that does not fit is that page's error, never a list's.
 */
export function mcpInstanceOf(item: ConnectionResponse): MCPInstance {
  const instance = readMcpInstance(item);
  if (!instance) {
    throw new Error(`Connection ${item.id} is not a readable MCP server`);
  }
  return instance;
}

/** The API connection record of an `openapi` connection; see mcpInstanceOf. */
export function openApiConnectionOf(
  item: ConnectionResponse
): OpenAPIConnection {
  const connection = readOpenApiConnection(item);
  if (!connection) {
    throw new Error(`Connection ${item.id} is not a readable API connection`);
  }
  return connection;
}

/**
 * The connections of each kind, in the order the list returned them. A
 * record that does not fit its kind's schema is left out and named in
 * `unreadable`, so one bad row never takes the whole list down.
 */
export function splitByKind(items: ConnectionResponse[]): {
  instances: MCPInstance[];
  openApiConnections: OpenAPIConnection[];
  unreadable: string[];
} {
  const instances: MCPInstance[] = [];
  const openApiConnections: OpenAPIConnection[] = [];
  const unreadable: string[] = [];
  for (const item of items) {
    if (item.kind === "mcp") {
      const instance = readMcpInstance(item);
      if (instance) instances.push(instance);
      else unreadable.push(item.name);
    } else {
      const connection = readOpenApiConnection(item);
      if (connection) openApiConnections.push(connection);
      else unreadable.push(item.name);
    }
  }
  return { instances, openApiConnections, unreadable };
}

/**
 * The verification status of an `mcp` connection as the API returned it,
 * read without parsing the whole record; null for an API connection.
 */
export function verificationStatusOf(item: ConnectionResponse): string | null {
  const verification = item.mcp?.verification;
  if (!verification || typeof verification !== "object") return null;
  const status = "status" in verification ? verification.status : null;
  return typeof status === "string" ? status : null;
}

/** What the caller may do with a connection, whatever its kind. */
export interface ConnectionRights {
  canEdit: boolean;
  canManage: boolean;
}

export function rightsOf(item: ConnectionResponse): ConnectionRights {
  return { canEdit: item.can_edit, canManage: item.can_manage };
}

/**
 * The mark a connection shows in a picker: an MCP server's as its instance
 * and spec resolve it, an API connection's from the API it points at.
 */
export function connectionIdentity(
  item: Pick<ConnectionResponse, "id" | "name" | "kind"> &
    Partial<Pick<ConnectionResponse, "openapi">>,
  instances: McpInstance[],
  servers: McpServer[]
): EntityIdentity {
  if (item.kind === "mcp") return mcpRefIdentity(item.id, instances, servers);
  const baseUrl = item.openapi?.base_url;
  return openApiIdentity({
    base_url: typeof baseUrl === "string" ? baseUrl : null,
    name: item.name,
  });
}
