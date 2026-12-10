import "server-only";
import { cache } from "react";
import type { StreamSourceResponse } from "@/api/client/types.gen";
import {
  listMCPServerInstances,
  listStreamSources,
  listWorkspaceEvents,
} from "@/lib/api";
import { feedApiQuery, type FeedState } from "@/lib/eventFeed";
import { optionalApiData, requireApiData } from "@/lib/server-resource";
import {
  sourceDisplay,
  type FeedSource,
  type SourceServer,
} from "@/lib/sourceDisplay";
import { sourceTypeBySlug, type SourceType } from "@/lib/sourceTypes";

export const FEED_PAGE = 50;

/**
 * Request-memoized read of one page of the feed, so a view is fetched once
 * per request (React `cache` dedupes within a single render); its key is the
 * request itself, as a string.
 */
const readFeedPage = cache(async (request: string) =>
  requireApiData(
    await listWorkspaceEvents(JSON.parse(request)),
    "workspace events"
  )
);

/** The page the view shows: from `before` when an older one is open. */
export function feedPage(state: FeedState, showPlatform: boolean) {
  const before =
    state.before && /^\d+$/.test(state.before)
      ? Number(state.before)
      : undefined;
  return readFeedPage(
    JSON.stringify({
      ...feedApiQuery(state, showPlatform),
      before,
      limit: FEED_PAGE,
    })
  );
}

/**
 * Every source of the given streams, named by what it watches. A list that
 * fails to load leaves its stream's events with their type alone: the feed is
 * not where a failed read of the sources is reported.
 */
export async function feedSources(
  streamIds: readonly string[],
  sourceTypes: SourceType[]
): Promise<Record<string, FeedSource>> {
  const [serversResult, ...sourcesResults] = await Promise.all([
    listMCPServerInstances(),
    ...streamIds.map((id) => listStreamSources(id)),
  ]);
  const servers = new Map(
    (optionalApiData(serversResult, "MCP servers") ?? []).map((server) => [
      server.id,
      server,
    ])
  );
  const out: Record<string, FeedSource> = {};
  sourcesResults.forEach((result, i) => {
    const streamId = streamIds[i];
    Object.assign(
      out,
      streamFeedSources(
        streamId,
        optionalApiData(result, `sources of stream ${streamId}`) ?? [],
        servers,
        sourceTypes
      )
    );
  });
  return out;
}

/** One stream's sources, already read, named by what they watch. */
export function streamFeedSources(
  streamId: string,
  sources: readonly StreamSourceResponse[],
  servers: ReadonlyMap<string, SourceServer>,
  sourceTypes: SourceType[]
): Record<string, FeedSource> {
  const out: Record<string, FeedSource> = {};
  for (const source of sources) {
    out[source.id] = {
      ...sourceDisplay(
        source,
        sourceTypeBySlug(sourceTypes, source.source_type),
        servers
      ),
      streamId,
    };
  }
  return out;
}
