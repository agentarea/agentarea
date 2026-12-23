import { notFound } from "next/navigation";
import { listDataplanes } from "@/lib/api";
import { optionalApiData } from "@/lib/server-resource";
import { getClientCached } from "../clientData";
import { ClientRunner } from "./ClientRunner";

export default async function ClientRunnerPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const client = await getClientCached(id);
  if (!client.has_runner) notFound();
  // Only workspace admins see the machines a client can be bound to.
  const machines = optionalApiData(await listDataplanes(), "machines");
  return <ClientRunner client={client} machines={machines} />;
}
