import { getConnection } from "@/lib/api";
import { requireApiData } from "@/lib/server-resource";
import { mcpInstanceOf, openApiConnectionOf } from "../connection-item";
import { loadToolPolicies } from "../toolPolicyData";
import { getConnectionCached, loadServerSpec } from "./connectionData";
import type { ConnectionUse } from "./ConnectionOverviewBody";
import { loadConsumers } from "./consumersData";
import MCPInstanceOverview from "./MCPInstanceOverview";
import OpenAPIConnectionOverview from "./OpenAPIConnectionOverview";

interface Props {
  params: Promise<{ id: string }>;
}

/** Who has the connection, and what the workspace lets its tools do. */
async function loadUse(
  id: string,
  kind: "mcp" | "openapi"
): Promise<ConnectionUse> {
  const [{ consumers, error }, toolPolicies] = await Promise.all([
    loadConsumers(id),
    loadToolPolicies({ kind, id }),
  ]);
  return { consumers, consumersError: error, toolPolicies };
}

export default async function ConnectionPage({ params }: Props) {
  const { id } = await params;
  const connection = await getConnectionCached(id);
  if (connection.kind === "openapi") {
    return (
      <OpenAPIConnectionOverview
        connection={openApiConnectionOf(connection)}
        use={await loadUse(id, "openapi")}
      />
    );
  }
  const instance = mcpInstanceOf(connection);

  const [serverSpec, use] = await Promise.all([
    loadServerSpec(instance),
    loadUse(id, "mcp"),
  ]);

  // Resolve bundle member names
  const memberNames: Record<string, string> = {};
  const jsonSpec = instance.json_spec;
  if (instance.transport === "bundle" && Array.isArray(jsonSpec.members)) {
    const members = jsonSpec.members as string[];
    const results = await Promise.all(
      members.map((memberId) => getConnection(memberId))
    );
    members.forEach((memberId, i) => {
      memberNames[memberId] = requireApiData(
        results[i],
        `MCP bundle member ${memberId}`
      ).name;
    });
  }

  return (
    <MCPInstanceOverview
      instance={instance}
      serverSpec={serverSpec}
      memberNames={memberNames}
      use={use}
      canEdit={connection.can_edit}
    />
  );
}
