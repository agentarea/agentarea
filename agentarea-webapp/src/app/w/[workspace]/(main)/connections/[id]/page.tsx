import { getConnection } from "@/lib/api";
import { requireApiData } from "@/lib/server-resource";
import { mcpInstanceOf, openApiConnectionOf } from "../connection-item";
import { getConnectionCached, loadServerSpec } from "./connectionData";
import { loadConsumers } from "./consumersData";
import MCPInstanceOverview from "./MCPInstanceOverview";
import OpenAPIConnectionOverview from "./OpenAPIConnectionOverview";

interface Props {
  params: Promise<{ id: string }>;
}

export default async function ConnectionPage({ params }: Props) {
  const { id } = await params;
  const connection = await getConnectionCached(id);
  if (connection.kind === "openapi") {
    return (
      <OpenAPIConnectionOverview connection={openApiConnectionOf(connection)} />
    );
  }
  const instance = mcpInstanceOf(connection);

  const [serverSpec, consumerResult] = await Promise.all([
    loadServerSpec(instance),
    loadConsumers(instance.id),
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
      consumers={consumerResult.consumers}
      consumersError={consumerResult.error}
      canEdit={connection.can_edit}
    />
  );
}
