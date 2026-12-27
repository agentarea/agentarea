"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { UsersRound } from "lucide-react";
import type { StreamSourceResponse } from "@/api/client/types.gen";
import DeleteButton from "@/components/DeleteButton";
import SourceMark from "@/components/SourceMark";
import { TableDateDisplay } from "@/components/Table/TableDateDisplay";
import { TableRowAction } from "@/components/Table/TableRowAction";
import { CopyableText } from "@/components/ui/copyable-text";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { StatusIndicator } from "@/components/ui/status-indicator";
import type { ApiResultLike } from "@/lib/api-errors";
import type { FeedSource } from "@/lib/sourceDisplay";
import { sourceTypeBySlug, type SourceType } from "@/lib/sourceTypes";
import { cn } from "@/lib/utils";
import SourceSenders from "./SourceSenders";

/**
 * The stream's sources, one unfolded at a time: how its events arrive, where it
 * reads from or is posted to, who may write to it, and delete.
 */
export default function StreamSourceList({
  streamId,
  sources,
  displays,
  types,
  viewerId,
  onDelete,
}: {
  streamId: string;
  sources: StreamSourceResponse[];
  displays: Record<string, FeedSource>;
  types: SourceType[];
  /** The viewer's identity: whose choice the senders are. */
  viewerId: string | undefined;
  onDelete: (sourceId: string) => Promise<ApiResultLike>;
}) {
  const t = useTranslations("EventsPage");
  const [chosenId, setChosenId] = useState<string | null>(
    sources.length === 1 ? sources[0].id : null
  );

  return (
    <ul className="flex flex-col gap-0.5 p-2">
      {sources.map((source) => {
        const display = displays[source.id];
        const chosen = chosenId === source.id;
        const type = sourceTypeBySlug(types, source.source_type);
        return (
          <li
            key={source.id}
            className={cn("group rounded-md", chosen && "bg-muted")}
          >
            <button
              type="button"
              aria-expanded={chosen}
              onClick={() => setChosenId(chosen ? null : source.id)}
              className={cn(
                "flex w-full min-w-0 items-center gap-2.5 rounded-md px-2 py-2 text-left",
                !chosen && "hover:bg-muted/60"
              )}
            >
              <SourceMark identity={display.identity} hueKey={display.name} />
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="truncate text-compact font-medium text-foreground">
                  {display.name}
                </span>
                {display.name !== display.typeName && (
                  <span className="truncate text-caption text-muted-foreground">
                    {display.typeName}
                  </span>
                )}
              </span>
              <SourceState source={source} />
            </button>
            {chosen && (
              <div className="flex flex-col gap-2 px-2 pb-2.5 pl-[46px]">
                <span className="text-caption text-muted-foreground">
                  {t(`streamPage.deliveries.${source.kind}`)}
                  {source.poll_error && (
                    <span className="text-destructive">
                      {" · "}
                      {source.poll_error}
                    </span>
                  )}
                </span>
                {display.address && (
                  <CopyableText text={display.address} className="max-w-full" />
                )}
                <span className="flex items-center gap-1">
                  {type?.admits_senders && (
                    <Popover>
                      <PopoverTrigger asChild>
                        <TableRowAction
                          icon={<UsersRound />}
                          title={t("sources.senders.label")}
                        >
                          {t("streamPage.senders")}
                        </TableRowAction>
                      </PopoverTrigger>
                      <PopoverContent
                        align="start"
                        className="w-96 max-w-[calc(100vw-2rem)] p-3"
                      >
                        <SourceSenders
                          streamId={streamId}
                          sourceId={source.id}
                          messenger={type.name}
                          senders={source.senders}
                          chosenByOther={
                            !!source.senders_set_by &&
                            source.senders_set_by !== viewerId
                          }
                        />
                      </PopoverContent>
                    </Popover>
                  )}
                  {/* The platform's own source is no one's to delete. */}
                  {source.kind !== "platform" && (
                    <DeleteButton
                      itemId={source.id}
                      itemName={display.name}
                      onDelete={onDelete}
                      title={t("sources.deleteTitle")}
                      description={t("sources.deleteDescription", {
                        name: display.name,
                      })}
                      rowAction
                    />
                  )}
                </span>
              </div>
            )}
          </li>
        );
      })}
    </ul>
  );
}

/** Whether the source is working: its last poll, or that it receives. */
export function SourceState({ source }: { source: StreamSourceResponse }) {
  const t = useTranslations("EventsPage");
  if (source.poll_error) {
    return (
      <StatusIndicator
        size="sm"
        kind="failed"
        aria-label={t("streamPage.pollFailed")}
        title={source.poll_error}
      />
    );
  }
  if (source.kind === "poll") {
    return source.polled_at ? (
      <TableDateDisplay
        dateString={source.polled_at}
        relative
        relativeDays={5}
      />
    ) : (
      <StatusIndicator
        size="sm"
        kind="queued"
        aria-label={t("sources.notPolledYet")}
      />
    );
  }
  return (
    <StatusIndicator
      size="sm"
      kind="active"
      aria-label={t("streamPage.receiving")}
    />
  );
}
