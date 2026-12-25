"use client";

import { useState, useTransition } from "react";
import { useFormatter, useLocale, useTranslations } from "next-intl";
import { formatDistanceToNow } from "date-fns";
import { ru } from "date-fns/locale";
import { Trash2 } from "lucide-react";
import type { ApiKeyResponse } from "@/api/client/types.gen";
import BaseModal from "@/components/BaseModal";
import EmptyState from "@/components/EmptyState";
import ApiKeysScene from "@/components/illustrations/ApiKeysScene";
import Table, { type Column } from "@/components/Table/Table";
import { TableRowAction } from "@/components/Table/TableRowAction";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { formatDate } from "@/lib/dates";
import { getApiKeyStatusPresentation } from "@/lib/status";
import { revokeAPIKeyAction } from "./actions";
import CreateAPIKeyDialog from "./components/CreateAPIKeyDialog";

type APIKeyStatusType = "active" | "revoked" | "expired"; // pragma: allowlist secret

type APIKey = ApiKeyResponse & { status: APIKeyStatusType };

export function RevokeKeyAction({
  apiKey,
  onError,
}: {
  apiKey: Pick<APIKey, "id" | "name">;
  onError: (message: string | null) => void;
}) {
  const t = useTranslations("APIKeysPage");
  const router = useWorkspaceRouter();
  const [, startTransition] = useTransition();

  const revoke = async () => {
    const result = await revokeAPIKeyAction(apiKey.id);
    if (result.error) {
      onError(`${t("error.revokeFailed")}: ${result.error}`);
      return;
    }
    onError(null);
    startTransition(() => router.refresh());
  };

  return (
    <BaseModal
      type="delete"
      title={t("revoke.title")}
      description={t("revoke.description", { keyName: apiKey.name })}
      confirmLabel={t("revoke.button")}
      onConfirm={revoke}
    >
      <TableRowAction variant="destructiveOutline" icon={<Trash2 />}>
        {t("revoke.button")}
      </TableRowAction>
    </BaseModal>
  );
}

export default function APIKeysClient({
  initialKeys,
}: {
  initialKeys: APIKey[];
}) {
  const t = useTranslations("APIKeysPage");
  const locale = useLocale();
  const format = useFormatter();

  const keys = initialKeys;

  const dateLocale = locale === "ru" ? ru : undefined;

  const [createOpen, setCreateOpen] = useState(false);
  const [createSession, setCreateSession] = useState(0);
  const [revokeError, setRevokeError] = useState<string | null>(null);

  const columns: Column<APIKey>[] = [
    {
      header: t("table.name"),
      accessor: "name",
      cellClassName: "max-w-[320px]",
      render: (value) => (
        <span className="block truncate text-control font-medium">
          {value as string}
        </span>
      ),
    },
    {
      header: t("table.tokenPrefix"),
      accessor: "token_prefix",
      headerClassName: "w-[140px]",
      cellClassName:
        "whitespace-nowrap font-mono text-caption text-muted-foreground",
      render: (value) => `${value as string}…`,
    },
    {
      header: t("table.access"),
      accessor: "models_only",
      headerClassName: "w-[130px]",
      cellClassName: "whitespace-nowrap text-caption text-muted-foreground",
      render: (value, item) =>
        item?.agent_id
          ? t("access.agent")
          : value
            ? t("access.models")
            : t("access.workspace"),
    },
    {
      header: t("table.status"),
      accessor: "status",
      headerClassName: "w-[120px]",
      render: (value) => {
        const status = value as APIKeyStatusType;
        const presentation = getApiKeyStatusPresentation(status);
        return (
          <StatusIndicator kind={presentation.kind}>
            {t(`status.${status}`)}
          </StatusIndicator>
        );
      },
    },
    {
      header: t("table.created"),
      accessor: "created_at",
      headerClassName: "w-[120px]",
      cellClassName: "whitespace-nowrap text-caption text-muted-foreground",
      render: (value) => formatDate(format, value as string),
    },
    {
      header: t("table.expires"),
      accessor: "expires_at",
      headerClassName: "w-[120px]",
      cellClassName: "whitespace-nowrap text-caption text-muted-foreground",
      render: (value) =>
        value ? formatDate(format, value as string) : t("never"),
    },
    {
      header: t("table.lastUsed"),
      accessor: "last_accessed_at",
      headerClassName: "w-[150px]",
      cellClassName: "whitespace-nowrap text-caption text-muted-foreground",
      render: (value) =>
        value
          ? formatDistanceToNow(new Date(value as string), {
              addSuffix: true,
              locale: dateLocale,
            })
          : t("never"),
    },
    {
      header: "",
      accessor: "actions",
      headerClassName: "w-0",
      cellClassName: "text-right",
      render: (_, item) =>
        item?.status === "active" ? (
          <RevokeKeyAction apiKey={item} onError={setRevokeError} />
        ) : null,
    },
  ];

  return (
    <>
      {revokeError && (
        <p role="alert" className="mb-3 text-body text-status-danger">
          {revokeError}
        </p>
      )}
      {keys.length === 0 ? (
        <EmptyState
          title={t("noKeys")}
          description={t("noKeysDescription")}
          hints={[
            { text: t("noKeysHintCreate") },
            { text: t("noKeysHintUse") },
            { text: t("noKeysHintRevoke") },
          ]}
          visual={<ApiKeysScene />}
          action={{
            label: t("createKey"),
            onClick: () => {
              setCreateSession((session) => session + 1);
              setCreateOpen(true);
            },
          }}
        />
      ) : (
        <Table data={keys} columns={columns} />
      )}

      {/* Outside the empty/table switch: the refresh after creating the
          first key swaps that branch, and the new key must stay on screen. */}
      <CreateAPIKeyDialog
        key={createSession}
        open={createOpen}
        onOpenChange={setCreateOpen}
      />
    </>
  );
}
