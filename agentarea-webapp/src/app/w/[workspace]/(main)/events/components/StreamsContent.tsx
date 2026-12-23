import { getTranslations } from "next-intl/server";
import type { StreamResponse } from "@/api/client/types.gen";
import EmptyState from "@/components/EmptyState";
import GridAndTableViews from "@/components/GridAndTableViews/GridAndTableViews";
import EventsScene from "@/components/illustrations/EventsScene";
import { StreamAvatar } from "@/components/StreamAvatar";
import {
  listMCPServerInstances,
  listStreams,
  listStreamSources,
  listStreamSourceTypes,
} from "@/lib/api";
import { isPlatformStream } from "@/lib/platformStream";
import { optionalApiData, requireApiData } from "@/lib/server-resource";
import { sourceDisplay, type SourceDisplay } from "@/lib/sourceDisplay";
import { sourceTypeBySlug } from "@/lib/sourceTypes";
import StreamCard from "./StreamCard";
import StreamLastEvent from "./StreamLastEvent";
import StreamSourcesSummary from "./StreamSourcesSummary";

export default async function StreamsContent({
  search,
  viewMode,
}: {
  search: string;
  viewMode: string;
}) {
  const [t, tCommon, tTriggers, streamsResult] = await Promise.all([
    getTranslations("EventsPage"),
    getTranslations("Common"),
    getTranslations("TriggersPage"),
    listStreams(),
  ]);
  // The platform's stream is named and described by the platform.
  const streams = requireApiData(streamsResult, "streams").map((stream) =>
    isPlatformStream(stream)
      ? {
          ...stream,
          name: t("streams.platformName"),
          description: t("streams.platformDescription"),
        }
      : stream
  );
  // What feeds each stream, named as its Sources tab names it. A list that
  // fails to load shows the stream as having none yet.
  const own = streams.filter((stream) => !isPlatformStream(stream));
  const [typesResult, serversResult, ...sourcesResults] = await Promise.all([
    listStreamSourceTypes(),
    listMCPServerInstances(),
    ...own.map((stream) => listStreamSources(stream.id)),
  ]);
  const types = optionalApiData(typesResult, "stream source types") ?? [];
  const servers = new Map(
    (optionalApiData(serversResult, "MCP servers") ?? []).map((server) => [
      server.id,
      server,
    ])
  );
  const sourcesOf: Record<string, SourceDisplay[]> = {};
  own.forEach((stream, i) => {
    sourcesOf[stream.id] = (
      optionalApiData(sourcesResults[i], `sources of stream ${stream.id}`) ?? []
    ).map((source) =>
      sourceDisplay(
        source,
        sourceTypeBySlug(types, source.source_type),
        servers
      )
    );
  });
  const summary = (stream: StreamResponse) => (
    <StreamSourcesSummary
      sources={sourcesOf[stream.id] ?? []}
      platform={isPlatformStream(stream)}
    />
  );
  const lastEvent = (stream: StreamResponse) => (
    <StreamLastEvent
      at={stream.last_event_at}
      summary={stream.last_event_summary}
      none={t("streams.noEvents")}
    />
  );
  const query = search.trim().toLowerCase();
  // The streams something arrived on lately come first; quiet ones last.
  const shown = (
    query
      ? streams.filter(
          (s) =>
            s.name.toLowerCase().includes(query) ||
            s.description.toLowerCase().includes(query)
        )
      : streams
  ).toSorted((a, b) =>
    (b.last_event_at ?? "").localeCompare(a.last_event_at ?? "")
  );

  if (streams.length === 0) {
    return (
      <EmptyState
        title={t("noStreams")}
        visual={<EventsScene />}
        description={t("noStreamsDescription")}
        action={{ label: tTriggers("createTrigger"), href: "/triggers/create" }}
      />
    );
  }

  // As the Projects table: a tile, the name and a line of description, then
  // the plain columns in the table's muted 13px.
  const columns = [
    {
      header: t("streams.name"),
      accessor: "name",
      rowLink: true,
      render: (name: unknown, stream?: StreamResponse) =>
        stream && (
          <div className="flex min-w-0 items-center gap-2.5">
            <StreamAvatar stream={stream} size={28} />
            <div className="min-w-0">
              <div className="truncate text-control font-medium text-foreground">
                {String(name)}
              </div>
              {stream.description && (
                <div className="max-w-md truncate text-caption text-muted-foreground">
                  {stream.description}
                </div>
              )}
            </div>
          </div>
        ),
    },
    {
      header: t("streams.sources"),
      accessor: "kind",
      headerClassName: "hidden w-[320px] md:table-cell",
      cellClassName: "hidden md:table-cell",
      render: (_value: unknown, stream?: StreamResponse) => (
        <span className="block min-w-0 text-compact text-muted-foreground">
          {stream && summary(stream)}
        </span>
      ),
    },
    {
      header: t("streams.lastEvent"),
      accessor: "last_event_at",
      headerClassName: "w-[360px]",
      cellClassName: "w-[360px]",
      render: (_value: unknown, stream?: StreamResponse) =>
        stream && (
          <span className="block w-[200px] text-compact md:w-[360px]">
            {lastEvent(stream)}
          </span>
        ),
    },
  ];

  return (
    <GridAndTableViews
      viewMode={viewMode}
      data={shown}
      columns={columns}
      itemLink={(stream: StreamResponse) => `/events/${stream.id}`}
      // StreamCard is a LinkedCard: it owns its surface and its link.
      wrapCardContent={false}
      cardContent={(stream: StreamResponse) => (
        <StreamCard
          stream={stream}
          sources={summary(stream)}
          lastEvent={lastEvent(stream)}
        />
      )}
      emptyState={
        <EmptyState
          title={t("noMatchingStreams")}
          variant="noMatches"
          action={{ label: tCommon("clearSearch"), href: "/events/streams" }}
        />
      }
    />
  );
}
