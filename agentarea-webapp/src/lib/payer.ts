import "server-only";
import type { Session } from "@ory/client-fetch";
import { identityToProfile, resolveIdentityProfiles } from "@/lib/identities";

/**
 * The account a workspace is paid from, named as people know it: its owner's
 * email, else their name. Null when the identity provider does not tell.
 */
export async function payerLabel(
  ownerUserId: string,
  session: Session
): Promise<string | null> {
  const profile =
    session.identity?.id === ownerUserId
      ? identityToProfile(session.identity)
      : (await resolveIdentityProfiles([ownerUserId])).get(ownerUserId);
  return profile?.email ?? profile?.name ?? profile?.username ?? null;
}
