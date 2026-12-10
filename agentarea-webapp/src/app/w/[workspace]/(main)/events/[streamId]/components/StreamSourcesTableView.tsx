"use client";

import { useTranslations } from "next-intl";
import { UsersRound } from "lucide-react";
import type { StreamSourceResponse } from "@/api/client/types.gen";
import DeleteButton from "@/components/DeleteButton";
import EmptyState from "@/components/EmptyState";
import EventsScene from "@/components/illustrations/EventsScene";
import SourceMark from "@/components/SourceMark";
import Table from "@/components/Table/Table";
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
import { sourceDisplay, type SourceServer } from "@/lib/sourceDisplay";
import { sourceTypeBySlug, type SourceType } from "@/lib/sourceTypes";
import SourceSenders from "./SourceSenders";

/**
 * Where the stream's events come from, as the tables elsewhere: what each
 * source watches (a site, a channel of an MCP server) with its logo and kind,
 * how its events arrive, where it reads from or is posted to, its state, who
 * may write to it (a bot), and delete.
 */
export default function StreamSourcesTableView({
  streamId,
  sources,
  types,
  servers,
  viewerId,
  onDelete,
}: {
  streamId: string;
  sources: StreamSourceResponse[];
  types: SourceType[];
  servers: SourceServer[];
  /** The viewer's identity: whose choice the senders are. */
  viewerId: string | undefined;
  onDelete: (sourceId: string) => Promise<ApiResultLike>;
}) {
  const t = useTranslations("EventsPage");

  if (sources.length === 0) {
    return (
      <EmptyState
        title={t("streamPage.noSources")}
        description={t("sources.empty")}
        // A tab inside the stream, not a page of its own: a smaller picture.
        visual={<EventsScene />}
        visualSize="md"
      />
    );
  }

  const serversById = new Map(servers.map((server) => [server.id, server]));
  const displayOf = (source: StreamSourceResponse) =>
    sourceDisplay(
      source,
      sourceTypeBySlug(types, source.source_type),
      serversById
    );
  const nameOf = (source: StreamSourceResponse) => displayOf(source).name;

  return (
    <Table<StreamSourceResponse>
      className="table-fixed"
      data={sources}
      columns={[
        {
          header: t("streamPage.source"),
          accessor: "source_type",
          render: (_value, source) => {
            if (!source) return null;
            const display = displayOf(source);
            return (
              <span className="flex min-w-0 items-center gap-2.5">
                <SourceMark identity={display.identity} hueKey={display.name} />
                <span className="flex min-w-0 flex-col">
                  <span className="truncate text-[13px] font-medium text-foreground">
                    {display.name}
                  </span>
                  {display.name !== display.typeName && (
                    <span className="truncate text-[11.5px] text-muted-foreground">
                      {display.typeName}
                    </span>
                  )}
                </span>
              </span>
            );
          },
        },
        {
          header: t("streamPage.delivery"),
          accessor: "kind",
          headerClassName: "hidden w-[140px] md:table-cell",
          cellClassName: "hidden w-[140px] md:table-cell",
          render: (value) => (
            <span className="text-[13px] text-muted-foreground">
              {t(`streamPage.deliveries.${String(value)}`)}
            </span>
          ),
        },
        {
          header: t("streamPage.address"),
          accessor: "webhook_url",
          headerClassName: "hidden w-[340px] lg:table-cell",
          cellClassName: "hidden w-[340px] lg:table-cell",
          render: (_value, source) => {
            const address = source && displayOf(source).address;
            return address ? (
              <CopyableText text={address} className="max-w-full" />
            ) : (
              <span className="text-[13px] text-muted-foreground">—</span>
            );
          },
        },
        {
          header: t("streamPage.state"),
          accessor: "polled_at",
          headerClassName: "w-[200px]",
          cellClassName: "w-[200px]",
          render: (_value, source) => {
            if (!source) return null;
            if (source.poll_error) {
              return (
                <StatusIndicator
                  size="sm"
                  kind="failed"
                  title={source.poll_error}
                >
                  {t("streamPage.pollFailed")}
                </StatusIndicator>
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
                <StatusIndicator size="sm" kind="queued">
                  {t("sources.notPolledYet")}
                </StatusIndicator>
              );
            }
            return (
              <StatusIndicator size="sm" kind="active">
                {t("streamPage.receiving")}
              </StatusIndicator>
            );
          },
        },
        {
          header: "",
          accessor: "id",
          headerClassName: "w-[220px]",
          cellClassName: "w-[220px] text-right",
          render: (_value, source) => {
            if (!source) return null;
            const type = sourceTypeBySlug(types, source.source_type);
            return (
              <span className="inline-flex items-center justify-end gap-1">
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
                      align="end"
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
                    itemName={nameOf(source)}
                    onDelete={onDelete}
                    title={t("sources.deleteTitle")}
                    description={t("sources.deleteDescription", {
                      name: nameOf(source),
                    })}
                    rowAction
                  />
                )}
              </span>
            );
          },
        },
      ]}
    />
  );
}
