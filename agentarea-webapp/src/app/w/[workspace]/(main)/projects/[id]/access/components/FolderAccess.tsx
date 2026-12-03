"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { Loader2, Mail, UserMinus, Users } from "lucide-react";
import EmptyState from "@/components/EmptyState";
import Table, { type Column } from "@/components/Table/Table";
import { TableRowAction } from "@/components/Table/TableRowAction";
import { EntityAvatar, nameInitials } from "@/components/ui/entity-avatar";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { StatusIndicator } from "@/components/ui/status-indicator";
import type { FolderPermission } from "@/lib/api";
import { formatApiError } from "@/lib/api-errors";
import { deterministicHue } from "@/lib/avatar-hue";
import {
  removeFolderPermissionAction,
  updateFolderPermissionAction,
} from "../actions";
import AddPeopleField, { type PersonOption } from "./AddPeopleField";

export type { PersonOption };

type Role = FolderPermission["role"];

const EDITABLE_ROLES: Role[] = ["viewer", "editor"];

function subjectLabel(permission: FolderPermission): string {
  const { name, email, id } = permission.subject;
  return name ?? email ?? id ?? permission.id;
}

function PersonCell({ permission }: { permission: FolderPermission }) {
  const t = useTranslations("ProjectAccess");
  const label = subjectLabel(permission);
  const pending = permission.status === "pending";
  const secondary =
    permission.subject.email && permission.subject.email !== label
      ? permission.subject.email
      : null;
  return (
    <span className="flex min-w-0 items-center gap-2.5">
      {pending ? (
        <EntityAvatar
          size={28}
          variant="soft"
          icon={<Mail strokeWidth={1.8} />}
        />
      ) : (
        <EntityAvatar
          size={28}
          variant="pigment"
          hue={deterministicHue(permission.id)}
          text={nameInitials(label)}
          aria-hidden
        />
      )}
      <span className="flex min-w-0 flex-col gap-0.5">
        <span className="truncate text-[13px] font-medium">{label}</span>
        {(secondary || pending) && (
          <span className="flex min-w-0 items-center gap-2 text-xs text-muted-foreground">
            {secondary && <span className="truncate">{secondary}</span>}
            {pending && (
              <StatusIndicator kind="queued">{t("pending")}</StatusIndicator>
            )}
          </span>
        )}
      </span>
    </span>
  );
}

function SourceText({ permission }: { permission: FolderPermission }) {
  const t = useTranslations("ProjectAccess");
  const source = permission.inherited_from;
  if (!permission.inherited || !source) {
    return <span className="text-muted-foreground">{t("direct")}</span>;
  }
  return (
    <span className="text-muted-foreground">
      {source.type === "workspace"
        ? t("fromWorkspace")
        : t("fromFolder", { name: source.name ?? source.id })}
    </span>
  );
}

function RoleCell({
  projectId,
  permission,
}: {
  projectId: string;
  permission: FolderPermission;
}) {
  const t = useTranslations("ProjectAccess");
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string | null>(null);

  const options = EDITABLE_ROLES.includes(permission.role)
    ? EDITABLE_ROLES
    : [...EDITABLE_ROLES, permission.role];

  const change = (role: Role) => {
    setError(null);
    startTransition(async () => {
      try {
        const res = await updateFolderPermissionAction(
          projectId,
          permission.id,
          role
        );
        if (res.error) setError(res.error);
      } catch (err) {
        console.error("Failed to change a folder role", err);
        setError(`${t("updateFailed")}: ${formatApiError(err)}`);
      }
    });
  };

  return (
    <span className="flex flex-col gap-1">
      <Select
        value={permission.role}
        onValueChange={(role) => change(role as Role)}
        disabled={permission.inherited || pending}
      >
        <SelectTrigger
          className="h-8 w-[140px] text-[13px]"
          aria-label={t("roleLabel")}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {options.map((role) => (
            <SelectItem key={role} value={role} className="text-[13px]">
              {t(`role.${role}`)}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {error && (
        <span className="form-error max-w-xs" role="alert">
          {error}
        </span>
      )}
    </span>
  );
}

function RemoveButton({
  projectId,
  permission,
}: {
  projectId: string;
  permission: FolderPermission;
}) {
  const t = useTranslations("ProjectAccess");
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string | null>(null);

  const remove = () => {
    setError(null);
    startTransition(async () => {
      try {
        const res = await removeFolderPermissionAction(
          projectId,
          permission.id
        );
        if (res.error) setError(res.error);
      } catch (err) {
        console.error("Failed to remove folder access", err);
        setError(`${t("removeFailed")}: ${formatApiError(err)}`);
      }
    });
  };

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
        data-busy={pending}
        disabled={pending}
        onClick={remove}
        icon={pending ? <Loader2 className="animate-spin" /> : <UserMinus />}
      >
        {t("remove")}
      </TableRowAction>
    </span>
  );
}

/** Who reaches a folder: the people with a role on it, and the way to add more. */
export default function FolderAccess({
  projectId,
  permissions,
  people,
}: {
  projectId: string;
  permissions: FolderPermission[];
  people: PersonOption[];
}) {
  const t = useTranslations("ProjectAccess");

  const columns: Column<FolderPermission>[] = [
    {
      header: t("person"),
      accessor: "subject",
      render: (_, permission) =>
        permission ? <PersonCell permission={permission} /> : null,
    },
    {
      header: t("roleColumn"),
      accessor: "role",
      headerClassName: "w-[180px]",
      render: (_, permission) =>
        permission ? (
          <RoleCell projectId={projectId} permission={permission} />
        ) : null,
    },
    {
      header: t("source"),
      accessor: "inherited_from",
      headerClassName: "w-[220px] max-md:hidden",
      cellClassName: "max-md:hidden text-xs",
      render: (_, permission) =>
        permission ? <SourceText permission={permission} /> : null,
    },
    {
      header: "",
      accessor: "actions",
      headerClassName: "w-0",
      cellClassName: "text-right",
      render: (_, permission) =>
        permission && !permission.inherited ? (
          <RemoveButton projectId={projectId} permission={permission} />
        ) : null,
    },
  ];

  return (
    <div className="space-y-4">
      <AddPeopleField projectId={projectId} people={people} />
      {permissions.length === 0 ? (
        <EmptyState
          icons={[Users]}
          title={t("emptyTitle")}
          description={t("emptyDescription")}
        />
      ) : (
        <Table data={permissions} columns={columns} />
      )}
    </div>
  );
}
