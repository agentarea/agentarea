"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { Loader2, Mail, UserMinus, Users } from "lucide-react";
import type { ProjectMcpInstanceRef } from "@/api/client";
import EmptyState from "@/components/EmptyState";
import EntityMark from "@/components/EntityMark";
import FormError from "@/components/FormError";
import Panel from "@/components/Panel";
import { PersonAvatar } from "@/components/PersonAvatar";
import Table, { type Column } from "@/components/Table/Table";
import { TableRowAction } from "@/components/Table/TableRowAction";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { Switch } from "@/components/ui/switch";
import { useViewerCapabilities } from "@/components/ViewerCapabilities";
import { useAttachableResources } from "@/hooks/use-attachable-resources";
import type { FolderPermission } from "@/lib/api";
import { formatApiError } from "@/lib/api-errors";
import type { EntityIdentity } from "@/lib/entity-identity";
import { mcpRefIdentity } from "@/lib/mcp/resolveMcpRef";
import {
  removeFolderPermissionAction,
  shareFolderAppAction,
  updateFolderAppRoleAction,
  updateFolderPermissionAction,
} from "../actions";
import { accessRows } from "./access-rows";
import AddPeopleField, { type PersonOption } from "./AddPeopleField";

export type { PersonOption };

type Role = FolderPermission["role"];
type AppRole = NonNullable<FolderPermission["app_role"]>;

const APP_CHOICES = ["none", "apps.viewer", "apps.operator"] as const;
type AppChoice = (typeof APP_CHOICES)[number];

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
        <PersonAvatar
          id={permission.subject.id}
          name={label}
          src={permission.subject.picture}
          size={28}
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

  if (permission.inherited) {
    return (
      <span className="text-[13px] text-muted-foreground">
        {t(`role.${permission.role}`)}
      </span>
    );
  }

  return (
    <span className="flex flex-col gap-1">
      <Select
        value={permission.role}
        onValueChange={(role) => change(role as Role)}
        disabled={pending}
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

function AppsCell({
  projectId,
  permission,
}: {
  projectId: string;
  permission: FolderPermission;
}) {
  const t = useTranslations("ProjectAccess");
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string | null>(null);

  const change = (choice: AppChoice) => {
    setError(null);
    const appRole: AppRole | null = choice === "none" ? null : choice;
    startTransition(async () => {
      try {
        const res = await updateFolderAppRoleAction(
          projectId,
          permission.id,
          permission.role,
          appRole
        );
        if (res.error) setError(res.error);
      } catch (err) {
        console.error("Failed to change an app role", err);
        setError(`${t("updateFailed")}: ${formatApiError(err)}`);
      }
    });
  };

  if (permission.inherited) {
    return (
      <span className="text-[13px] text-muted-foreground">
        {t(`appRole.${permission.app_role ?? "none"}`)}
      </span>
    );
  }

  return (
    <span className="flex flex-col gap-1">
      <Select
        value={permission.app_role ?? "none"}
        onValueChange={(choice) => change(choice as AppChoice)}
        disabled={permission.status === "pending" || pending}
      >
        <SelectTrigger
          className="h-8 w-[140px] text-[13px]"
          aria-label={t("appsLabel")}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {APP_CHOICES.map((choice) => (
            <SelectItem key={choice} value={choice} className="text-[13px]">
              {t(`appRole.${choice}`)}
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

function SharedAppRow({
  projectId,
  app,
  identity,
}: {
  projectId: string;
  app: ProjectMcpInstanceRef;
  identity: EntityIdentity;
}) {
  const t = useTranslations("ProjectAccess");
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string | null>(null);

  const toggle = (shared: boolean) => {
    setError(null);
    startTransition(async () => {
      try {
        const res = await shareFolderAppAction(projectId, app.id, shared);
        if (res.error) setError(res.error);
      } catch (err) {
        console.error("Failed to share an app into a folder", err);
        setError(`${t("shareFailed")}: ${formatApiError(err)}`);
      }
    });
  };

  return (
    <li className="space-y-2 px-4 py-2.5">
      <div className="flex items-center justify-between gap-3">
        <span className="flex min-w-0 items-center gap-2 text-[13px] font-medium">
          <EntityMark
            identity={identity}
            className="h-4 w-4 shrink-0 rounded-sm"
          />
          <span className="truncate">{app.name}</span>
        </span>
        <Switch
          checked={app.shared ?? false}
          onCheckedChange={toggle}
          disabled={pending}
          aria-label={t("shareToggle", { name: app.name })}
        />
      </div>
      {error && <FormError>{error}</FormError>}
    </li>
  );
}

/** The apps linked to the folder, and whether people with an app role here may open each. */
function SharedApps({
  projectId,
  apps,
}: {
  projectId: string;
  apps: ProjectMcpInstanceRef[];
}) {
  const t = useTranslations("ProjectAccess");
  // A folder guest cannot read the workspace's lists: their apps keep the
  // plain mark.
  const { access } = useViewerCapabilities();
  const { mcpInstances, mcpServers } = useAttachableResources({
    enabled: access !== "selected",
  });
  return (
    <Panel title={t("sharedApps")}>
      <p className="note px-4 pt-3">{t("sharedAppsHint")}</p>
      {apps.length === 0 ? (
        <div className="py-6 text-center text-sm text-muted-foreground">
          {t("noApps")}
        </div>
      ) : (
        <ul className="divide-y divide-zinc-200 dark:divide-zinc-700">
          {apps.map((app) => (
            <SharedAppRow
              key={app.id}
              projectId={projectId}
              app={app}
              identity={mcpRefIdentity(app.id, mcpInstances, mcpServers)}
            />
          ))}
        </ul>
      )}
    </Panel>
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
  apps,
}: {
  projectId: string;
  permissions: FolderPermission[];
  people: PersonOption[];
  apps: ProjectMcpInstanceRef[];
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
      header: t("appsColumn"),
      accessor: "app_role",
      headerClassName: "w-[180px]",
      render: (_, permission) =>
        permission ? (
          <AppsCell projectId={projectId} permission={permission} />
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
        <Table data={accessRows(permissions)} columns={columns} />
      )}
      <SharedApps projectId={projectId} apps={apps} />
    </div>
  );
}
