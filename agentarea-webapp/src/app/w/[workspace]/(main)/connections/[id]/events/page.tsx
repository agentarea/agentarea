import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";
import ContentBlock from "@/components/ContentBlock";
import EmptyState from "@/components/EmptyState";
import EventsScene from "@/components/illustrations/EventsScene";
import SectionLoadError from "@/components/SectionLoadError";
import Table from "@/components/Table/Table";
import Link from "@/components/WorkspaceLink";
import {
  eventSummary,
  mcpEventsServers,
  type McpEvent,
} from "../../../events/[streamId]/mcpEventsSource";
import { mcpInstanceOf } from "../../connection-item";
import { getConnectionCached } from "../connectionData";

interface Props {
  params: Promise<{ id: string }>;
}

/** What the connection can tell AgentArea about; a stream takes it as a source. */
export default async function ConnectionEventsPage({ params }: Props) {
  const { id } = await params;
  const connection = await getConnectionCached(id);
  const [offered] =
    connection.kind === "mcp"
      ? mcpEventsServers([mcpInstanceOf(connection)])
      : [];
  if (!offered) notFound();
  const t = await getTranslations("MCPServersPage.instanceDetail.events");

  return (
    <ContentBlock>
      {offered.error ? (
        <SectionLoadError message={offered.error} />
      ) : offered.events.length === 0 ? (
        <EmptyState
          title={t("empty")}
          description={t("emptyDescription")}
          visual={<EventsScene />}
          visualSize="md"
        />
      ) : (
        <div className="space-y-4">
          <p className="text-compact text-muted-foreground">
            {t.rich("howToReceive", {
              link: (chunks) => (
                <Link href="/events" className="font-medium text-link">
                  {chunks}
                </Link>
              ),
            })}
          </p>
          <Table<McpEvent & { id: string }>
            data={offered.events.map((event) => ({ ...event, id: event.name }))}
            className="table-fixed"
            columns={[
              {
                header: t("event"),
                accessor: "name",
                headerClassName: "w-1/2 md:w-2/5",
                render: (_value, event) =>
                  event && (
                    <div className="flex min-w-0 flex-col gap-0.5 py-1">
                      <span className="break-words text-sm font-semibold">
                        {event.title ?? event.name}
                      </span>
                      {event.title && (
                        <span className="break-all font-mono text-caption text-muted-foreground">
                          {event.name}
                        </span>
                      )}
                    </div>
                  ),
              },
              {
                header: t("when"),
                accessor: "description",
                render: (_value, event) =>
                  event && (
                    <span className="whitespace-normal break-words text-sm">
                      {eventSummary(event)}
                    </span>
                  ),
              },
            ]}
          />
        </div>
      )}
    </ContentBlock>
  );
}
