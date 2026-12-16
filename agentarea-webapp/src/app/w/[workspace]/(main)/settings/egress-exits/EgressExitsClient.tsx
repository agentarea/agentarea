"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { Globe, KeyRound, Pencil, Trash2 } from "lucide-react";
import type { EgressExitResponse } from "@/api/client/types.gen";
import BaseModal from "@/components/BaseModal";
import EmptyState from "@/components/EmptyState";
import FormError from "@/components/FormError";
import EgressScene from "@/components/illustrations/EgressScene";
import Table, { type Column } from "@/components/Table/Table";
import { TableRowAction } from "@/components/Table/TableRowAction";
import { deleteEgressExitAction } from "./actions";
import { egressExitToForm } from "./egress-exit-form";
import EgressExitFormDialog, {
  type EgressExitDialogTarget,
  type SecretChoices,
} from "./EgressExitFormDialog";

function RowActions({
  exit,
  onEdit,
  onError,
}: {
  exit: EgressExitResponse;
  onEdit: () => void;
  onError: (message: string | null) => void;
}) {
  const t = useTranslations("EgressExits");

  const remove = async () => {
    onError(null);
    const result = await deleteEgressExitAction(exit.id);
    if (!result.ok) onError(result.message);
  };

  return (
    <div className="flex items-center justify-end gap-1">
      <TableRowAction icon={<Pencil />} onClick={onEdit}>
        {t("actions.edit")}
      </TableRowAction>
      <BaseModal
        type="delete"
        title={t("delete.title")}
        description={t("delete.description", { name: exit.name })}
        onConfirm={remove}
      >
        <TableRowAction variant="destructiveOutline" icon={<Trash2 />}>
          {t("actions.delete")}
        </TableRowAction>
      </BaseModal>
    </div>
  );
}

/** The workspace's exits, which members add, edit and remove. */
export default function EgressExitsClient({
  exits,
  secrets,
}: {
  exits: EgressExitResponse[];
  secrets: Promise<SecretChoices>;
}) {
  const t = useTranslations("EgressExits");
  const [dialog, setDialog] = useState<{
    target: EgressExitDialogTarget;
    session: number;
  } | null>(null);
  const [error, setError] = useState<string | null>(null);

  const openDialog = (target: EgressExitDialogTarget) =>
    setDialog((previous) => ({
      target,
      session: (previous?.session ?? 0) + 1,
    }));

  const columns: Column<EgressExitResponse>[] = [
    {
      header: t("table.name"),
      accessor: "name",
      cellClassName: "max-w-[280px]",
      render: (_, exit) =>
        exit ? (
          <div className="min-w-0">
            <span className="block truncate text-control font-medium">
              {exit.name}
            </span>
            {exit.description && (
              <span className="block truncate text-caption text-muted-foreground">
                {exit.description}
              </span>
            )}
          </div>
        ) : null,
    },
    {
      header: t("table.proxy"),
      accessor: "upstream_url",
      cellClassName: "max-w-[280px]",
      render: (_, exit) =>
        exit ? (
          <span className="flex min-w-0 items-center gap-1.5 text-caption text-muted-foreground">
            <Globe aria-hidden className="h-3.5 w-3.5 shrink-0" />
            <span className="truncate font-mono">{exit.upstream_url}</span>
          </span>
        ) : null,
    },
    {
      header: t("table.credentials"),
      accessor: "username",
      headerClassName: "w-[200px]",
      render: (_, exit) =>
        exit?.username ? (
          <span className="flex min-w-0 items-center gap-1.5 text-caption">
            <span className="truncate font-mono">{exit.username}</span>
            {exit.password_secret_id && (
              <KeyRound
                aria-label={t("passwordFromSecret")}
                className="h-3.5 w-3.5 shrink-0 text-muted-foreground"
              />
            )}
          </span>
        ) : (
          <span className="text-caption text-muted-foreground">
            {t("noCredentials")}
          </span>
        ),
    },
    {
      header: "",
      accessor: "actions",
      headerClassName: "w-0",
      cellClassName: "text-right",
      render: (_, exit) =>
        exit ? (
          <RowActions
            exit={exit}
            onError={setError}
            onEdit={() =>
              openDialog({
                mode: "edit",
                exitId: exit.id,
                values: egressExitToForm(exit),
              })
            }
          />
        ) : null,
    },
  ];

  return (
    <div className="space-y-3">
      {error && <FormError>{error}</FormError>}
      {exits.length === 0 ? (
        <EmptyState
          title={t("empty.title")}
          description={t("empty.description")}
          visual={<EgressScene />}
          action={{
            label: t("add"),
            onClick: () => openDialog({ mode: "create" }),
          }}
        />
      ) : (
        <Table data={exits} columns={columns} />
      )}

      {dialog && (
        <EgressExitFormDialog
          key={dialog.session}
          target={dialog.target}
          secrets={secrets}
          open
          onOpenChange={(open) => {
            if (!open) setDialog(null);
          }}
        />
      )}
    </div>
  );
}
