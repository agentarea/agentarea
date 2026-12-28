import { notFound } from "next/navigation";
import { listConnectionAccounts, listConnectionPeople } from "@/lib/api";
import {
  lendConnectionAction,
  setConnectionSharingAction,
} from "@/lib/server-actions";
import { requireApiData } from "@/lib/server-resource";
import { loadWorkspaceMembers } from "../../../members/workspaceMembers";
import ConnectionAccess from "../../components/ConnectionAccess";
import type { ConnectionPerson } from "../../components/ConnectionSharing";
import { CustomerAccounts } from "../../components/CustomerAccounts";
import { openApiConnectionOf } from "../../connection-item";
import { getConnectionCached } from "../connectionData";

interface Props {
  params: Promise<{ id: string }>;
}

/** Everyone in the workspace but the connection's owner, and who of them has it. */
async function peopleOf(connectionId: string): Promise<ConnectionPerson[]> {
  const [loaded, lent] = await Promise.all([
    loadWorkspaceMembers(),
    listConnectionPeople(connectionId),
  ]);
  if (!loaded.ok) {
    throw new Error(
      loaded.reason === "failed" ? loaded.message : "No workspace"
    );
  }
  const { user_ids } = requireApiData(lent, "people of the connection");
  return loaded.members
    .filter((member) => member.user_id !== loaded.currentUser.id)
    .map((member) => ({
      id: member.user_id,
      name: member.display_name ?? member.email ?? member.user_id,
      email: member.email ?? null,
      lent: user_ids.includes(member.user_id),
    }));
}

export default async function ConnectionAccessPage({ params }: Props) {
  const { id } = await params;
  const connection = await getConnectionCached(id);
  // A managed connection's access is its manager's; it has no Access tab.
  if (connection.managed_by) notFound();
  const signedIn = connection.kind === "openapi" && connection.auth_config_id;
  const perCustomer =
    signedIn && openApiConnectionOf(connection).accounts === "end_user";
  const connected =
    perCustomer && connection.can_edit
      ? requireApiData(
          await listConnectionAccounts(connection.id),
          "connected accounts"
        )
      : null;
  const people =
    connection.personal && connection.is_owner
      ? await peopleOf(connection.id)
      : [];
  return (
    <ConnectionAccess
      personal={connection.personal}
      isOwner={connection.is_owner}
      people={people}
      onShare={setConnectionSharingAction.bind(null, connection.id)}
      onLend={lendConnectionAction.bind(null, connection.id)}
    >
      {signedIn && connection.can_edit && (
        <CustomerAccounts connectionId={connection.id} connected={connected} />
      )}
    </ConnectionAccess>
  );
}
