import { mcpInstanceOf, openApiConnectionOf } from "../../connection-item";
import { loadToolPolicies } from "../../toolPolicyData";
import { getConnectionCached } from "../connectionData";
import { loadConsumers } from "../consumersData";
import InstanceToolsView from "./InstanceToolsView";
import OpenAPIToolsView from "./OpenAPIToolsView";

interface Props {
  params: Promise<{ id: string }>;
}

export default async function ConnectionToolsPage({ params }: Props) {
  const { id } = await params;
  const connection = await getConnectionCached(id);
  if (connection.kind === "openapi") {
    const toolPolicies = await loadToolPolicies({ kind: "openapi", id });
    return (
      <OpenAPIToolsView
        connection={openApiConnectionOf(connection)}
        toolPolicies={toolPolicies}
      />
    );
  }
  const [{ consumers, error }, toolPolicies] = await Promise.all([
    loadConsumers(id),
    loadToolPolicies({ kind: "mcp", id }),
  ]);

  return (
    <InstanceToolsView
      instance={mcpInstanceOf(connection)}
      canEdit={connection.can_edit}
      consumers={consumers}
      consumersError={error}
      toolPolicies={toolPolicies}
    />
  );
}
