"use client";

import { useTranslations } from "next-intl";
import DeleteButton from "@/components/DeleteButton/DeleteButton";
import { deleteConnectionAction } from "./actions";

/**
 * Deleting a connection of either kind; the layout renders this only for a
 * caller who may manage it. Authorizing lives in the page's authorization
 * panel, not here: the header had no way to know whether OAuth could complete.
 */
export default function ConnectionHeaderControls({
  connectionId,
  connectionName,
}: {
  connectionId: string;
  connectionName: string;
}) {
  const t = useTranslations("MCPServersPage.delete");
  const tCommon = useTranslations("Common");

  return (
    <div className="flex flex-wrap items-center gap-2 py-1 sm:flex-nowrap">
      <DeleteButton
        size="xs"
        itemId={connectionId}
        itemName={connectionName}
        onDelete={deleteConnectionAction}
        redirectPath="/connections"
        title={t("title")}
        description={tCommon("deleteDescription", { itemName: connectionName })}
        errorMessages={{
          failedToDelete: t("failed"),
          unexpectedError: t("failed"),
        }}
      />
    </div>
  );
}
