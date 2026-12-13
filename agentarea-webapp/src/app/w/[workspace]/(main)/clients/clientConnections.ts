import type { ClientResponse } from "@/api/client";

/**
 * A client's connections of both kinds (ADR-0071), each tagged with the kind
 * of the list the API returned it in.
 */
export function clientConnections(
  client: Pick<ClientResponse, "mcp_instances" | "openapi_connections">
) {
  return [
    ...(client.mcp_instances ?? []).map((ref) => ({
      ...ref,
      kind: "mcp" as const,
    })),
    ...(client.openapi_connections ?? []).map((ref) => ({
      ...ref,
      kind: "openapi" as const,
    })),
  ];
}

export type ClientConnection = ReturnType<typeof clientConnections>[number];
