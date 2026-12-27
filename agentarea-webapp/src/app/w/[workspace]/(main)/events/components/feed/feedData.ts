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
import { sourceDisplay, type FeedSource } from "@/lib/sourceDisplay";
import { sourceTypeBySlug, type SourceType } from "@/lib/sourceTypes";

/** Enough events for a screen of stories, several of which fold into one row. */
export const FEED_PAGE = 100;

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
export function feedPage(state: FeedState) {
  const before =
    state.before && /^\d+$/.test(state.before)
      ? Number(state.before)
      : undefined;
  return readFeedPage(
    JSON.stringify({
      ...feedApiQuery(state),
      before,
      limit: FEED_PAGE,
    })
  );
}

/** Sources as the API gives them, and each named by what it watches. */
export interface FeedSources {
  sources: StreamSourceResponse[];
  displays: Record<string, FeedSource>;
}

/**
 * Every source of the given streams. A list that fails to load leaves its
 * stream's events with their type alone: the feed is not where a failed read
 * of the sources is reported.
 */
export async function feedSources(
  streamIds: readonly string[],
  sourceTypes: SourceType[]
): Promise<FeedSources> {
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
  const out: FeedSources = { sources: [], displays: {} };
  sourcesResults.forEach((result, i) => {
    const streamId = streamIds[i];
    const sources =
      optionalApiData(result, `sources of stream ${streamId}`) ?? [];
    out.sources.push(...sources);
    for (const source of sources) {
      out.displays[source.id] = {
        ...sourceDisplay(
          source,
          sourceTypeBySlug(sourceTypes, source.source_type),
          servers
        ),
        streamId,
      };
    }
  });
  return out;
}
