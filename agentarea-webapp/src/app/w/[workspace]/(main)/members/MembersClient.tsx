"use client";

import { useCallback, useMemo, useState } from "react";
import { useTranslations } from "next-intl";
import { useSearchParams } from "next/navigation";
import { AdminOnlyHint } from "@/components/AdminOnlyState";
import ContentBlock from "@/components/ContentBlock";
import { useViewerCapabilities } from "@/components/ViewerCapabilities";
import type { MemberWork, WorkspaceInvitation } from "@/lib/api";
import { InvitationsTable } from "./components/InvitationsTable";
import {
  InviteButton,
  InviteDialog,
  type FolderOption,
} from "./components/InviteDialog";
import {
  getMemberAccess,
  getMemberLabel,
  getMemberSecondaryLabel,
  isMembersTab,
  sortInvitations,
  sortMembers,
  type CurrentUser,
  type DisplayMember,
  type InvitationsOrder,
  type MembersOrder,
  type MembersTab,
} from "./components/membersShared";
import { MembersTable } from "./components/MembersTable";
import { MembersToolbar } from "./components/MembersToolbar";

interface MembersClientProps {
  members: DisplayMember[];
  /** What each member the viewer may remove owns here, by user id. */
  memberWork: Record<string, MemberWork | null>;
  invitations: WorkspaceInvitation[];
  /** The folders an invitation can share, for the invite dialog. */
  folders: FolderOption[];
  currentUser: CurrentUser;
  ownerUserId: string | null;
  workspaceName: string;
}

export default function MembersClient({
  members,
  memberWork,
  invitations,
  folders,
  currentUser,
  ownerUserId,
  workspaceName,
}: MembersClientProps) {
  const t = useTranslations("MembersPage");
  const searchParams = useSearchParams();
  const { canAdminister } = useViewerCapabilities();

  // The tab lives in client state so switching is instant; the URL is kept in
  // sync for deep links without a server round-trip (which re-fetched members
  // and identity profiles on every click).
  const tabParam = searchParams.get("tab");
  const [tab, setTabState] = useState<MembersTab>(
    canAdminister && isMembersTab(tabParam) ? tabParam : "members"
  );
  const setTab = useCallback((next: MembersTab) => {
    setTabState(next);
    const url = new URL(window.location.href);
    if (next === "members") url.searchParams.delete("tab");
    else url.searchParams.set("tab", next);
    window.history.replaceState(window.history.state, "", url);
  }, []);

  const [query, setQuery] = useState("");
  const [order, setOrder] = useState<MembersOrder>("access");
  const [invitationsOrder, setInvitationsOrder] =
    useState<InvitationsOrder>("expires");
  const [inviteOpen, setInviteOpen] = useState(false);
  const [inviteSession, setInviteSession] = useState(0);
  const openInvite = useCallback(() => {
    setInviteSession((session) => session + 1);
    setInviteOpen(true);
  }, []);

  const q = query.trim().toLowerCase();
  const accessLabels = useMemo(
    () => ({
      owner: t("accessOwner").toLowerCase(),
      member: t("accessMember").toLowerCase(),
    }),
    [t]
  );

  const visibleMembers = useMemo(() => {
    const filtered = q
      ? members.filter((m) =>
          [
            m.user_id,
            getMemberLabel(m, currentUser),
            getMemberSecondaryLabel(m, currentUser),
            accessLabels[getMemberAccess(m, ownerUserId)],
          ]
            .filter(Boolean)
            .join(" ")
            .toLowerCase()
            .includes(q)
        )
      : members;
    return sortMembers(filtered, order, ownerUserId);
  }, [members, q, currentUser, accessLabels, ownerUserId, order]);

  const visibleInvitations = useMemo(() => {
    const anyone = t("anyoneWithLink");
    const filtered = q
      ? invitations.filter((inv) =>
          (inv.email || anyone).toLowerCase().includes(q)
        )
      : invitations;
    return sortInvitations(filtered, invitationsOrder, anyone);
  }, [invitations, q, t, invitationsOrder]);

  return (
    <ContentBlock
      header={{
        breadcrumb: [{ label: t("title") }],
        description: t("descriptionForWorkspace", { workspace: workspaceName }),
        controls: canAdminister ? (
          <InviteButton onClick={openInvite} />
        ) : (
          <div className="flex items-center gap-3">
            <AdminOnlyHint action="invitePeople" className="max-sm:hidden" />
            <InviteButton onClick={openInvite} disabled />
          </div>
        ),
      }}
      subheader={
        <MembersToolbar
          tab={tab}
          onTabChange={setTab}
          counts={{ members: members.length, invitations: invitations.length }}
          showInvitations={canAdminister}
          onQueryChange={setQuery}
          order={order}
          onOrderChange={setOrder}
          invitationsOrder={invitationsOrder}
          onInvitationsOrderChange={setInvitationsOrder}
        />
      }
    >
      {tab === "members" ? (
        <MembersTable
          members={visibleMembers}
          memberWork={memberWork}
          currentUser={currentUser}
          ownerUserId={ownerUserId}
          workspaceName={workspaceName}
          query={q}
          onInvite={canAdminister ? openInvite : undefined}
        />
      ) : (
        <InvitationsTable
          invitations={visibleInvitations}
          query={q}
          onInvite={openInvite}
        />
      )}

      {canAdminister && (
        <InviteDialog
          key={inviteSession}
          folders={folders}
          open={inviteOpen}
          onOpenChange={setInviteOpen}
          onCreated={() => setTab("invitations")}
        />
      )}
    </ContentBlock>
  );
}
