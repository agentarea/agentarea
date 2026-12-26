import type {
  ClientResponse,
  DataplaneResponse,
  McpServerInstanceResponse,
} from "@/api/client/types.gen";

/** Something bound to a machine: a harness client or an MCP connection. */
export interface MachineUse {
  key: string;
  name: string;
  href: string;
}

export interface Machine {
  id: string;
  name: string;
  connected: boolean;
  lastSeenAt: string | null;
  joinTokenId: string | null;
  hostsMcp: boolean;
  harnesses: string[];
  uses: MachineUse[];
  /** The names of everything that stops when the machine is revoked. */
  stops: string[];
}

/** The workspace's machines that are not revoked, each with what is bound to it. */
export function toMachines(
  dataplanes: DataplaneResponse[],
  clients: Pick<ClientResponse, "id" | "name" | "dataplane_id">[],
  connections: Pick<
    McpServerInstanceResponse,
    "id" | "name" | "dataplane_id" | "run_on"
  >[]
): Machine[] {
  const live = dataplanes.filter((dataplane) => !dataplane.revoked_at);
  const mcpHosts = live.filter(({ roles }) => roles.includes("mcp"));
  // Connections that run on any machine stop only with the last one that hosts them.
  const onAny = connections.filter(({ run_on }) => run_on === "machines");

  return live.map((dataplane) => {
    const hostsMcp = dataplane.roles.includes("mcp");
    const uses = [
      ...clients
        .filter((client) => client.dataplane_id === dataplane.id)
        .map(({ id, name }) => ({ key: id, name, href: `/clients/${id}` })),
      ...connections
        .filter((connection) => connection.dataplane_id === dataplane.id)
        .map(({ id, name }) => ({ key: id, name, href: `/connections/${id}` })),
    ];
    const lastHost = hostsMcp && mcpHosts.length === 1;

    return {
      id: dataplane.id,
      name: dataplane.name,
      connected: dataplane.connected,
      lastSeenAt: dataplane.last_seen_at,
      joinTokenId: dataplane.join_token_id,
      hostsMcp,
      harnesses: dataplane.harnesses,
      uses,
      stops: [...uses, ...(lastHost ? onAny : [])].map(({ name }) => name),
    };
  });
}
