import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { AdminOnlyState } from "@/components/AdminOnlyState";
import { listClients, listDataplanes, listMCPServerInstances } from "@/lib/api";
import { apiErrorMessage, type ApiResultLike } from "@/lib/api-errors";
import InfrastructureBlock from "../InfrastructureBlock";
import { toMachines } from "./machine";
import MachinesClient from "./MachinesClient";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("Infrastructure");
  return { title: t("title") };
}

export default async function MachinesPage() {
  const [t, dataplanes, clients, connections] = await Promise.all([
    getTranslations("Infrastructure.machines"),
    listDataplanes(),
    listClients(),
    listMCPServerInstances(),
  ]);

  // Only workspace admins may see the machines.
  if (dataplanes.status === 403) {
    return (
      <InfrastructureBlock section="machines">
        <AdminOnlyState what="machines" />
      </InfrastructureBlock>
    );
  }

  // All three: a revoke has to name everything it stops.
  if (!dataplanes.data || !clients.data || !connections.data) {
    const failed = [dataplanes, clients, connections].find(
      (result: ApiResultLike) => !result.data
    ) as ApiResultLike;
    console.error("Failed to load machines", failed);
    return (
      <MachinesClient
        list={{
          ok: false,
          message: apiErrorMessage(failed, t("loadFailed")),
        }}
      />
    );
  }

  return (
    <MachinesClient
      list={{
        ok: true,
        machines: toMachines(dataplanes.data, clients.data, connections.data),
      }}
    />
  );
}
