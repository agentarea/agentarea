import type { AgentResponse } from "@/api/client/types.gen";

/**
 * How a connection is actually used by the workspace's agents, derived from the
 * agents' own tool configs. Mirrors the reverse lookup the
 * `/mcp-server-instances/{id}/consumers` endpoint performs per instance —
 * computed here from one `listAgents()` call so the list page does not issue
 * one full agent scan per row.
 */
export interface ConnectionUsage {
  /** Agents that attach this connection. */
  agents: number;
  /** Distinct tools granted across those agents; `null` when at least one agent is granted every tool. */
  grantedTools: number | null;
  /** Folders the connection is linked into. */
  folders: string[];
}

/** A folder as the projects list returns it, with its linked connections of both kinds. */
export interface FolderLinks {
  name: string;
  connections?: { id: string }[] | null;
}

/** A connection as usage keys it: an agent names it by id or name, under its kind's tool type. */
export interface ConnectionKey {
  id: string;
  name: string;
  kind: "mcp" | "openapi";
}

/**
 * A raw agent tool-config references a connection by UUID or by name, under
 * the tool type of its kind — the same rule the backend applies in
 * `_mcp_config_matches`. Names are matched within a kind only. A
 * `connection` entry (ADR-0071) names a connection of either kind by its id.
 */
export function buildConnectionUsage(
  agents: AgentResponse[],
  connectionKeys: ConnectionKey[],
  folders: FolderLinks[] = []
): Record<string, ConnectionUsage> {
  const keyById = new Map<string, string>();
  const ids = new Set(connectionKeys.map((connection) => connection.id));
  for (const connection of connectionKeys) {
    keyById.set(`${connection.kind}:${connection.id}`, connection.id);
    if (connection.name) {
      keyById.set(`${connection.kind}:${connection.name}`, connection.id);
    }
  }

  const grantedByConnection = new Map<string, Set<string>>();
  const agentsByConnection = new Map<string, number>();
  const wildcardConnections = new Set<string>();

  for (const agent of agents) {
    // One agent may list the same connection once; count it once per config.
    const seen = new Set<string>();
    for (const toolConfig of agent.tools ?? []) {
      if (
        toolConfig.type !== "mcp" &&
        toolConfig.type !== "openapi" &&
        toolConfig.type !== "connection"
      ) {
        continue;
      }
      const connectionId =
        toolConfig.type === "connection"
          ? ids.has(toolConfig.name)
            ? toolConfig.name
            : undefined
          : keyById.get(`${toolConfig.type}:${toolConfig.name}`);
      if (!connectionId || seen.has(connectionId)) continue;
      seen.add(connectionId);
      agentsByConnection.set(
        connectionId,
        (agentsByConnection.get(connectionId) ?? 0) + 1
      );

      const allowed = toolConfig.settings?.allowed_tools;
      if (allowed == null) {
        wildcardConnections.add(connectionId);
        continue;
      }
      const granted =
        grantedByConnection.get(connectionId) ?? new Set<string>();
      // An API connection's settings list operation names; an MCP server's, permissions.
      for (const permission of allowed) {
        granted.add(
          typeof permission === "string" ? permission : permission.tool_name
        );
      }
      grantedByConnection.set(connectionId, granted);
    }
  }

  const usage: Record<string, ConnectionUsage> = {};
  for (const connection of connectionKeys) {
    usage[connection.id] = {
      agents: agentsByConnection.get(connection.id) ?? 0,
      grantedTools: wildcardConnections.has(connection.id)
        ? null
        : (grantedByConnection.get(connection.id)?.size ?? 0),
      folders: folders
        .filter((folder) =>
          folder.connections?.some((ref) => ref.id === connection.id)
        )
        .map((folder) => folder.name),
    };
  }
  return usage;
}

export interface LastDispatch {
  status: string;
  at: string | null;
  error: string | null;
}

/**
 * The connection's last tool call, written by the execution activity on every
 * dispatch. Absent means no agent has called this connection yet — which is a
 * different fact from a failed verification.
 */
export function readLastDispatch(value: unknown): LastDispatch | null {
  if (!value || typeof value !== "object") return null;
  const record = value as Record<string, unknown>;
  const status = typeof record.status === "string" ? record.status : null;
  if (!status) return null;
  const rawError = record.error;
  return {
    status,
    at: typeof record.at === "string" ? record.at : null,
    error:
      typeof rawError === "string"
        ? rawError
        : rawError && typeof rawError === "object"
          ? ((rawError as { message?: unknown }).message as string) || null
          : null,
  };
}
