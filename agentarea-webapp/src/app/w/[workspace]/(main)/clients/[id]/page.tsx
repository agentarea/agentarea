import { getNow } from "next-intl/server";
import { listAgents, listDataplanes } from "@/lib/api";
import { optionalApiData, requireApiData } from "@/lib/server-resource";
import { getClientCached } from "./clientData";
import ClientOverview from "./ClientOverview";

export default async function ClientPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const [client, now] = await Promise.all([getClientCached(id), getNow()]);
  if (!client.has_runner) {
    return <ClientOverview client={client} runner={null} now={now} />;
  }
  // Only workspace admins see the machines; others see whether it is bound.
  const [machines, agents] = await Promise.all([
    listDataplanes().then((result) => optionalApiData(result, "machines")),
    listAgents().then((result) => requireApiData(result, "agents")),
  ]);
  return (
    <ClientOverview
      client={client}
      now={now}
      runner={{
        machine: client.dataplane_id
          ? (machines?.find((m) => m.id === client.dataplane_id)?.name ?? null)
          : undefined,
        agents: agents.filter((agent) => agent.client_id === id),
      }}
    />
  );
}
