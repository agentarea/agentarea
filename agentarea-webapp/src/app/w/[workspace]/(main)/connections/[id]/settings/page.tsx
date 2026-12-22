import { mcpInstanceOf, openApiConnectionOf } from "../../connection-item";
import { bindsEgressExit } from "../../egress-exit";
import { loadEgressExitChoices } from "../../egressExitsData";
import { runsOnAMachine } from "../../machine";
import { loadMachineChoices } from "../../machinesData";
import { getConnectionCached, loadServerSpec } from "../connectionData";
import MCPInstanceSettings from "./MCPInstanceSettings";
import OpenAPIConnectionSettings from "./OpenAPIConnectionSettings";

interface Props {
  params: Promise<{ id: string }>;
}

export default async function ConnectionSettingsPage({ params }: Props) {
  const { id } = await params;
  const connection = await getConnectionCached(id);
  if (connection.kind === "openapi") {
    return (
      <OpenAPIConnectionSettings connection={openApiConnectionOf(connection)} />
    );
  }
  const instance = mcpInstanceOf(connection);

  const [serverSpec, egressExits, machines] = await Promise.all([
    loadServerSpec(instance),
    bindsEgressExit(instance.transport) ? loadEgressExitChoices() : null,
    runsOnAMachine(instance.transport) ? loadMachineChoices() : null,
  ]);

  return (
    <MCPInstanceSettings
      instance={instance}
      canEdit={connection.can_edit}
      canManage={connection.can_manage}
      serverSpec={serverSpec}
      egressExits={egressExits}
      machines={machines}
    />
  );
}
