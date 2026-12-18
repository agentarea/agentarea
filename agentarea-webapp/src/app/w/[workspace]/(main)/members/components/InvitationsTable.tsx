"use client";

import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { Link2, Loader2, Mail, Unlink } from "lucide-react";
import EmptyState from "@/components/EmptyState";
import MembersScene from "@/components/illustrations/MembersScene";
import Table, { type Column } from "@/components/Table/Table";
import { TableRowAction } from "@/components/Table/TableRowAction";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import type { WorkspaceInvitation } from "@/lib/api";
import { formatApiError } from "@/lib/api-errors";
import type { StatusKind } from "@/lib/status";
import { formatDate } from "@/utils/dateUtils";
import { revokeInvitationAction } from "../actions";
import { getInvitationStatus, type InvitationStatusKey } from "./membersShared";

interface InvitationsTableProps {
  invitations: WorkspaceInvitation[];
  query: string;
  onInvite: () => void;
}

const STATUS_KIND: Record<InvitationStatusKey, StatusKind> = {
  pending: "queued",
  soon: "attention",
  today: "attention",
  expired: "cancelled",
};

function RecipientCell({ invitation }: { invitation: WorkspaceInvitation }) {
  const t = useTranslations("MembersPage");
  const byEmail = Boolean(invitation.email);
  return (
    <span className="flex min-w-0 items-center gap-2.5">
      <EntityAvatar
        size={28}
        variant="soft"
        icon={
          byEmail ? <Mail strokeWidth={1.8} /> : <Link2 strokeWidth={1.8} />
        }
      />
      <span className="flex min-w-0 flex-col gap-0.5">
        <span className="truncate text-control font-medium">
          {invitation.email || t("anyoneWithLink")}
        </span>
        <span className="truncate text-caption text-muted-foreground">
          {byEmail ? t("emailInvitation") : t("linkInvitation")}
        </span>
      </span>
    </span>
  );
}

function InvitationStatusCell({
  invitation,
  now,
}: {
  invitation: WorkspaceInvitation;
  now: Date;
}) {
  const t = useTranslations("MembersPage");
  const status = getInvitationStatus(invitation, now);
  const label =
    status.key === "expired"
      ? t("statusExpired")
      : status.key === "today"
        ? t("statusExpiresToday")
        : status.key === "soon"
          ? t("statusExpiresIn", { days: status.days })
          : t("statusPending");
  return (
    <StatusIndicator kind={STATUS_KIND[status.key]}>{label}</StatusIndicator>
  );
}

function RevokeButton({ invitation }: { invitation: WorkspaceInvitation }) {
  const t = useTranslations("MembersPage");
  const router = useWorkspaceRouter();
  const [pending, startTransition] = useTransition();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const revoke = () => {
    setBusy(true);
    setError(null);
    startTransition(async () => {
      try {
        const res = await revokeInvitationAction(invitation.id);
        if (res.error) {
          setError(res.error);
          return;
        }
        router.refresh();
      } catch (err) {
        console.error("Failed to revoke invitation", err);
        setError(`${t("revokeFailed")}: ${formatApiError(err)}`);
      } finally {
        setBusy(false);
      }
    });
  };

  const isBusy = busy && pending;
  return (
    <span className="inline-flex items-center gap-2">
      {error && (
        <span className="form-error max-w-xs text-left" role="alert">
          {error}
        </span>
      )}
      <TableRowAction
        variant="destructiveOutline"
        className="data-[busy=true]:opacity-100"
        data-busy={isBusy}
        disabled={isBusy}
        onClick={revoke}
        icon={isBusy ? <Loader2 className="animate-spin" /> : <Unlink />}
      >
        {t("revoke")}
      </TableRowAction>
    </span>
  );
}

export function InvitationsTable({
  invitations,
  query,
  onInvite,
}: InvitationsTableProps) {
  const t = useTranslations("MembersPage");
  const locale = useLocale();
  // One clock for the whole table, so every row agrees on "today".
  const [now] = useState(() => new Date());

  if (invitations.length === 0) {
    return query ? (
      <EmptyState
        variant="noMatches"
        title={t("noInvitationsMatchTitle", { query })}
        description={t("noMatchDescription")}
      />
    ) : (
      <EmptyState
        visual={<MembersScene />}
        title={t("noInvitationsTitle")}
        description={t("noInvitationsDescription")}
        action={{ label: t("invitePeople"), onClick: onInvite }}
      />
    );
  }

  const columns: Column<WorkspaceInvitation>[] = [
    {
      header: t("recipient"),
      accessor: "email",
      render: (_, inv) => (inv ? <RecipientCell invitation={inv} /> : null),
    },
    {
      header: t("scopeColumn"),
      accessor: "scope",
      headerClassName: "w-[150px] max-md:hidden",
      cellClassName:
        "max-md:hidden whitespace-nowrap text-caption text-muted-foreground",
      render: (_, inv) =>
        inv?.whole_workspace === false
          ? t("scopeFolders", { count: inv.grants?.length ?? 0 })
          : t("scopeWhole"),
    },
    {
      header: t("status"),
      accessor: "status",
      headerClassName: "w-[170px]",
      render: (_, inv) =>
        inv ? <InvitationStatusCell invitation={inv} now={now} /> : null,
    },
    {
      header: t("sent"),
      accessor: "created_at",
      headerClassName: "w-[120px]",
      cellClassName: "whitespace-nowrap text-caption text-muted-foreground",
      render: (value) => formatDate(value as string, locale),
    },
    {
      header: t("expires"),
      accessor: "expires_at",
      headerClassName: "w-[120px]",
      cellClassName: "whitespace-nowrap text-caption text-muted-foreground",
      render: (value) => formatDate(value as string, locale),
    },
    {
      header: "",
      accessor: "actions",
      headerClassName: "w-0",
      cellClassName: "text-right",
      render: (_, inv) => (inv ? <RevokeButton invitation={inv} /> : null),
    },
  ];

  return <Table data={invitations} columns={columns} />;
}
