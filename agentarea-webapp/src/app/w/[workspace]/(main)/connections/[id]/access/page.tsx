import { notFound } from "next/navigation";
import { listConnectionAccounts } from "@/lib/api";
import { setConnectionSharingAction } from "@/lib/server-actions";
import { requireApiData } from "@/lib/server-resource";
import ConnectionAccess from "../../components/ConnectionAccess";
import { CustomerAccounts } from "../../components/CustomerAccounts";
import { openApiConnectionOf } from "../../connection-item";
import { getConnectionCached } from "../connectionData";

interface Props {
  params: Promise<{ id: string }>;
}

export default async function ConnectionAccessPage({ params }: Props) {
  const { id } = await params;
  const connection = await getConnectionCached(id);
  // A managed connection's access is its manager's; it has no Access tab.
  if (connection.managed_by) notFound();
  const signedIn = connection.kind === "openapi" && connection.auth_config_id;
  const perCustomer =
    signedIn && openApiConnectionOf(connection).accounts === "end_user";
  const accounts =
    perCustomer && connection.can_edit
      ? requireApiData(
          await listConnectionAccounts(connection.id),
          "connected accounts"
        ).items
      : [];
  return (
    <ConnectionAccess
      personal={connection.personal}
      isOwner={connection.is_owner}
      onShare={setConnectionSharingAction.bind(null, connection.id)}
    >
      {signedIn && connection.can_edit && (
        <CustomerAccounts
          connectionId={connection.id}
          perCustomer={Boolean(perCustomer)}
          accounts={accounts}
        />
      )}
    </ConnectionAccess>
  );
}
