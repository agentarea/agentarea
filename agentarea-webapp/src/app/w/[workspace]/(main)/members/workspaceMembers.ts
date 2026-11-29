import "server-only";
import { cache } from "react";
import {
  getMemberWork,
  listWorkspaceMembers,
  type MemberWork,
} from "@/lib/api";
import { formatApiError } from "@/lib/api-errors";
import { getAuthContext } from "@/lib/getAuthContext";
import { resolveIdentityProfiles } from "@/lib/identities";
import { getWorkspaceContext } from "@/lib/workspace-context";
import type { CurrentUser, DisplayMember } from "./components/membersShared";

export type WorkspaceMembers =
  | {
      ok: true;
      members: DisplayMember[];
      ownerUserId: string | null;
      currentUser: CurrentUser;
      workspaceName: string | null;
    }
  | { ok: false; reason: "noWorkspace" }
  | { ok: false; reason: "failed"; message: string };

/**
 * What each member the viewer may remove owns here (the owner removes anyone
 * else, a member only leaves), shown in the removal dialog. A member whose
 * work could not be loaded maps to null.
 */
export async function loadRemovableWork(
  members: DisplayMember[],
  ownerUserId: string | null,
  viewerId: string | null
): Promise<Record<string, MemberWork | null>> {
  const removable = members.filter(
    (m) =>
      m.user_id !== ownerUserId &&
      (m.user_id === viewerId ||
        (ownerUserId !== null && ownerUserId === viewerId))
  );
  const loaded = await Promise.all(
    removable.map(async (m) => {
      const { data, error } = await getMemberWork(m.user_id);
      if (error || !data) {
        console.error("Failed to load what a member owns", error);
        return [m.user_id, null] as const;
      }
      return [m.user_id, data] as const;
    })
  );
  return Object.fromEntries(loaded);
}

/**
 * The workspace's members as people, not ids, with the owner worked out.
 * Request-memoized: the members list, a member's layout and its tab pages all
 * read it.
 */
export const loadWorkspaceMembers = cache(
  async (): Promise<WorkspaceMembers> => {
    const [{ workspaceId, userId, email, name, username }, { active }] =
      await Promise.all([getAuthContext(), getWorkspaceContext()]);
    if (!workspaceId) return { ok: false, reason: "noWorkspace" };

    const res = await listWorkspaceMembers();
    // A failed call is not an empty workspace. Reporting "no members" when the
    // membership graph is down hides an outage behind a plausible screen.
    if (res.error) {
      return {
        ok: false,
        reason: "failed",
        message: formatApiError(res.error),
      };
    }

    // The API knows profile details for the caller only; look the rest up in
    // the identity provider.
    const raw = res.data ?? [];
    const profiles = await resolveIdentityProfiles(raw.map((m) => m.user_id));
    const members: DisplayMember[] = raw.map((m) => {
      const profile = profiles.get(m.user_id);
      if (!profile) return m;
      return {
        ...m,
        email: m.email ?? profile.email,
        display_name: m.display_name ?? profile.name ?? profile.email,
      };
    });

    // A personal workspace is owned by the user whose id it carries, so the
    // owner is known even when the API leaves `owner_user_id` out.
    const ownerUserId =
      members.find((member) => member.is_owner)?.user_id ??
      active?.owner_user_id ??
      (active && userId && active.id === userId ? userId : null);

    return {
      ok: true,
      members,
      ownerUserId,
      currentUser: { id: userId, email, name, username },
      workspaceName: active?.name ?? null,
    };
  }
);
