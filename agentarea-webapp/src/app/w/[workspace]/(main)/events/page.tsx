import { Suspense } from "react";
import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock";
import {
  listStreams,
  listStreamSourceTypes,
  listStreamSubscriptions,
  listTriggers,
  listWorkspaceEvents,
} from "@/lib/api";
import { feedHref, liveQuery, parseFeedState } from "@/lib/eventFeed";
import { getServerSession } from "@/lib/ory/flows";
import { isPlatformStream, memberSourceTypes } from "@/lib/platformStream";
import { optionalApiData, requireApiData } from "@/lib/server-resource";
import { deleteStreamSourceAction } from "./[streamId]/actions";
import AddSourceDialog from "./[streamId]/components/AddSourceDialog";
import EventsRail, { type RailStream } from "./components/EventsRail";
import FeedActiveFilters from "./components/feed/FeedActiveFilters";
import FeedContent from "./components/feed/FeedContent";
import { feedSources } from "./components/feed/feedData";
import FeedEventPanelServer from "./components/feed/FeedEventPanelServer";
import FeedEventSidePanel from "./components/feed/FeedEventSidePanel";
import { FeedLiveProvider } from "./components/feed/FeedLive";
import { FeedSelectionProvider } from "./components/feed/FeedSelection";
import FeedSkeleton, {
  FeedEventPanelSkeleton,
} from "./components/feed/FeedSkeleton";
import FeedToolbar from "./components/feed/FeedToolbar";
import NewStreamDialog from "./components/NewStreamDialog";
import StreamHeader, { type StreamListener } from "./components/StreamHeader";
import StreamSourcesSheet from "./components/StreamSourcesSheet";

export const metadata: Metadata = { title: "Events" };

/** Who takes a stream's events: its triggers and the streams it is forwarded to, by name. */
async function streamListeners(
  streamId: string,
  streams: RailStream[]
): Promise<{
  listeners: StreamListener[];
  processors: number;
  external: number;
}> {
  const [subscriptionsResult, triggersResult] = await Promise.all([
    listStreamSubscriptions(streamId),
    listTriggers(),
  ]);
  const subscriptions = requireApiData(
    subscriptionsResult,
    "stream subscriptions"
  );
  const triggers = new Map(
    (optionalApiData(triggersResult, "triggers") ?? []).map((t) => [
      t.id,
      t.name,
    ])
  );
  const listeners = subscriptions.flatMap((sub): StreamListener[] => {
    const off = sub.status !== "active";
    if (sub.trigger_id) {
      const name = triggers.get(sub.trigger_id);
      return name ? [{ id: sub.trigger_id, kind: "trigger", name, off }] : [];
    }
    if (sub.kind !== "forward") return [];
    return sub.output_stream_ids.flatMap((id) => {
      const stream = streams.find((s) => s.id === id);
      return stream ? [{ id, kind: "stream", name: stream.name, off }] : [];
    });
  });
  return {
    // Those that work come first.
    listeners: listeners.sort((a, b) => Number(a.off) - Number(b.off)),
    processors: subscriptions.filter((sub) => sub.kind === "processor").length,
    external: subscriptions.filter((sub) => sub.kind === "external").length,
  };
}

/**
 * Everything that happens in the workspace, newest first and live: its streams
 * on the left, what they brought on the right, one row per story. A chosen
 * stream narrows the feed and is headed by what feeds it and who takes it.
 */
export default async function EventsPage({
  searchParams,
}: {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}) {
  const [t, params, streamsResult, typesResult, countsResult] =
    await Promise.all([
      getTranslations("EventsPage"),
      searchParams,
      listStreams(),
      listStreamSourceTypes(),
      listWorkspaceEvents({ limit: 1 }),
    ]);
  const state = parseFeedState(params);
  const streams = requireApiData(streamsResult, "streams").map((s) => ({
    id: s.id,
    // The platform's stream is named by the platform, not by a member.
    name: isPlatformStream(s) ? t("streams.platformName") : s.name,
    description: isPlatformStream(s)
      ? t("streams.platformDescription")
      : s.description,
    kind: s.kind,
    lastEventAt: s.last_event_at ?? null,
  }));
  const sourceTypes = requireApiData(typesResult, "stream source types");
  const counts =
    optionalApiData(countsResult, "event counts")?.facets?.streams ?? null;
  const chosen = streams.find((s) => s.id === state.stream);
  const own = chosen && !isPlatformStream(chosen) ? chosen : undefined;
  const [{ sources, displays }, listening, session] = await Promise.all([
    feedSources(
      (chosen ? [chosen] : streams)
        .filter((s) => !isPlatformStream(s))
        .map((s) => s.id),
      sourceTypes
    ),
    own && streamListeners(own.id, streams),
    own && getServerSession(),
  ]);
  const { event, ...filters } = state;

  return (
    <FeedLiveProvider query={liveQuery(state)}>
      <FeedSelectionProvider serverEvent={event}>
        <ContentBlock
          className="flex overflow-hidden p-0"
          header={{
            breadcrumb: chosen
              ? [{ label: t("title"), href: "/events" }, { label: chosen.name }]
              : [{ label: t("title") }],
            description: chosen
              ? chosen.description || undefined
              : t("description"),
            // The platform's stream has one fixed source: nothing to add.
            controls: own ? (
              <AddSourceDialog
                key={own.id}
                streamId={own.id}
                types={memberSourceTypes(sourceTypes)}
              />
            ) : chosen ? undefined : (
              <NewStreamDialog
                types={memberSourceTypes(sourceTypes)}
                taken={streams.map((s) => s.name)}
              />
            ),
          }}
          subheader={<FeedToolbar streams={streams} sources={displays} />}
        >
          <EventsRail streams={streams} counts={counts} chosen={state.stream} />
          <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
            {own && listening && (
              <StreamHeader
                streamId={own.id}
                sources={sources}
                displays={displays}
                listeners={listening.listeners}
                processors={listening.processors}
                external={listening.external}
                state={filters}
                settings={
                  <StreamSourcesSheet
                    key={own.id}
                    streamId={own.id}
                    sources={sources}
                    displays={displays}
                    types={sourceTypes}
                    viewerId={session?.identity?.id}
                    onDelete={deleteStreamSourceAction.bind(null, own.id)}
                  />
                }
              />
            )}
            <div className="min-h-0 min-w-0 flex-1 overflow-y-auto px-4 py-5">
              <FeedActiveFilters
                state={filters}
                streams={streams}
                sourceTypes={sourceTypes}
                sources={displays}
              />
              <Suspense key={feedHref(filters)} fallback={<FeedSkeleton />}>
                <FeedContent
                  state={state}
                  streams={streams}
                  sourceTypes={sourceTypes}
                  sources={displays}
                />
              </Suspense>
            </div>
          </div>
          <FeedEventSidePanel streams={streams} sourceTypes={sourceTypes}>
            {event && (
              <Suspense key={event} fallback={<FeedEventPanelSkeleton />}>
                <FeedEventPanelServer
                  eventId={event}
                  streams={streams}
                  sourceTypes={sourceTypes}
                />
              </Suspense>
            )}
          </FeedEventSidePanel>
        </ContentBlock>
      </FeedSelectionProvider>
    </FeedLiveProvider>
  );
}
