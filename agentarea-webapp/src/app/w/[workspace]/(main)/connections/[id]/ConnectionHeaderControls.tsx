"use client";

import { useTranslations } from "next-intl";
import { MessageSquare } from "lucide-react";
import DeleteButton from "@/components/DeleteButton/DeleteButton";
import { Button } from "@/components/ui/button";
import WorkspaceLink from "@/components/WorkspaceLink";
import { deleteConnectionAction } from "./actions";

/**
 * The connection's header actions: try it in a chat, with the connection
 * already attached, and delete it (only for a caller who may manage it).
 * Authorizing lives in the page's authorization panel, not here: the header
 * had no way to know whether OAuth could complete.
 */
export default function ConnectionHeaderControls({
  connectionId,
  connectionName,
  canManage,
}: {
  connectionId: string;
  connectionName: string;
  canManage: boolean;
}) {
  const t = useTranslations("MCPServersPage.delete");
  const tPage = useTranslations("MCPServersPage");
  const tCommon = useTranslations("Common");

  return (
    <div className="flex flex-wrap items-center gap-2 py-1 sm:flex-nowrap">
      <Button size="xs" variant="outline" asChild>
        <WorkspaceLink
          href={`/workplace?connection=${encodeURIComponent(connectionId)}`}
        >
          <MessageSquare className="h-3.5 w-3.5" />
          {tPage("tryInChat")}
        </WorkspaceLink>
      </Button>
      {canManage && (
        <DeleteButton
          size="xs"
          itemId={connectionId}
          itemName={connectionName}
          onDelete={deleteConnectionAction}
          redirectPath="/connections"
          title={t("title")}
          description={tCommon("deleteDescription", {
            itemName: connectionName,
          })}
          errorMessages={{
            failedToDelete: t("failed"),
            unexpectedError: t("failed"),
          }}
        />
      )}
    </div>
  );
}
