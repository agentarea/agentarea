import { getFormatter, getTranslations } from "next-intl/server";
import { Archive } from "lucide-react";
import {
  EmptyRow,
  SectionCard,
  SectionCardHead,
} from "@/components/Overview/OverviewCard";
import { WorkspaceIcon } from "@/components/WorkspaceIcon";
import { listArchivedWorkspaces } from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { relativeTime } from "@/lib/dates";
import { RestoreWorkspaceButton } from "./RestoreWorkspaceButton";

/** The archived workspaces the caller may restore; nothing when there are none. */
export async function ArchivedWorkspaces() {
  const [t, format, res] = await Promise.all([
    getTranslations("AllWorkspacesPage"),
    getFormatter(),
    listArchivedWorkspaces(),
  ]);
  if (res.data?.length === 0) return null;
  if (!res.data) {
    console.error("Failed to load the archived workspaces", res.error);
  }

  const now = new Date();
  return (
    <div className="px-4 pb-6 md:px-10">
      <SectionCard>
        <SectionCardHead
          icon={<Archive />}
          title={t("archived")}
          count={res.data?.length}
        />
        {res.data ? (
          res.data.map((workspace) => (
            <div
              key={workspace.id}
              className="flex items-center gap-2.5 border-b border-border/60 px-[15px] py-2.5 last:border-b-0"
            >
              <WorkspaceIcon workspace={workspace} size={20} />
              <span className="min-w-0 flex-1 truncate text-body font-medium">
                {workspace.name}
              </span>
              {workspace.archived_at && (
                <span className="hidden whitespace-nowrap text-caption text-muted-foreground sm:inline">
                  {relativeTime(format, workspace.archived_at, now)}
                </span>
              )}
              <RestoreWorkspaceButton slug={workspace.slug} />
            </div>
          ))
        ) : (
          <EmptyRow text={apiErrorMessage(res, t("archivedFailed"))} />
        )}
      </SectionCard>
    </div>
  );
}
