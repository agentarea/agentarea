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

/** The MCP server record of an `mcp` connection. */
export function mcpInstanceOf(item: ConnectionResponse): MCPInstance {
  if (item.kind !== "mcp" || !item.mcp) {
    throw new Error(`Connection ${item.id} is not an MCP server`);
  }
  return zMcpServerInstanceResponse.parse({ ...item.mcp, ...ownFields(item) });
}

/** The API connection record of an `openapi` connection, with its rights. */
export function openApiConnectionOf(
  item: ConnectionResponse
): OpenAPIConnection {
  if (item.kind !== "openapi" || !item.openapi) {
    throw new Error(`Connection ${item.id} is not an API connection`);
  }
  return zOpenApiConnectionResponse.parse({
    ...item.openapi,
    ...ownFields(item),
    can_edit: item.can_edit,
    can_manage: item.can_manage,
  });
}

/** The connections of each kind, in the order the list returned them. */
export function splitByKind(items: ConnectionResponse[]): {
  instances: MCPInstance[];
  openApiConnections: OpenAPIConnection[];
} {
  return {
    instances: items.filter((i) => i.kind === "mcp").map(mcpInstanceOf),
    openApiConnections: items
      .filter((i) => i.kind === "openapi")
      .map(openApiConnectionOf),
  };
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
