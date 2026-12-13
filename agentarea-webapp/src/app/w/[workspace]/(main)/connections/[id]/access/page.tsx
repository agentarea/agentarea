import { notFound } from "next/navigation";
import {
  setMCPServerInstanceSharingAction,
  setOpenAPIConnectionSharingAction,
} from "@/lib/server-actions";
import ConnectionAccess from "../../components/ConnectionAccess";
import { getConnectionCached } from "../connectionData";

interface Props {
  params: Promise<{ id: string }>;
}

export default async function ConnectionAccessPage({ params }: Props) {
  const { id } = await params;
  const connection = await getConnectionCached(id);
  // A managed connection's access is its manager's; it has no Access tab.
  if (connection.managed_by) notFound();
  // Sharing is not on /connections yet: each kind keeps its own route.
  return (
    <ConnectionAccess
      personal={connection.personal}
      isOwner={connection.is_owner}
      onShare={
        connection.kind === "mcp"
          ? setMCPServerInstanceSharingAction.bind(null, connection.id)
          : setOpenAPIConnectionSharingAction.bind(null, connection.id)
      }
    />
  );
}
