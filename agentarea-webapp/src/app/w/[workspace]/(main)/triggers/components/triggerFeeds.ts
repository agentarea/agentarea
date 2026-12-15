import "server-only";
import type { TriggerResponse } from "@/api/client/types.gen";
import {
  listMCPServerInstances,
  listStreams,
  listStreamSources,
  listStreamSourceTypes,
} from "@/lib/api";
import { isPlatformStream } from "@/lib/platformStream";
import { optionalApiData } from "@/lib/server-resource";
import { sourceDisplay, type SourceDisplay } from "@/lib/sourceDisplay";
import { sourceTypeBySlug } from "@/lib/sourceTypes";
import { isChannelType } from "../../channels/new/channelRequest";

/** What a stream trigger listens to: its stream and the sources feeding it. */
export interface TriggerFeed {
  name: string;
  platform: boolean;
  /** A channel writes to it: a source of a type a channel is made of. */
  channel: boolean;
  sources: SourceDisplay[];
}

/**
 * The feed of every stream the given triggers listen to, by stream id, each
 * source named by what it watches, as the Events pages name it. A list that
 * fails to load leaves its triggers with the stream alone: a list of
 * automations is not where a failed read of sources is reported.
 */
export async function triggerFeeds(
  triggers: readonly TriggerResponse[]
): Promise<Map<string, TriggerFeed>> {
  const [streamsResult, typesResult, serversResult] = await Promise.all([
    listStreams(),
    listStreamSourceTypes(),
    listMCPServerInstances(),
  ]);
  const listened = new Set(
    triggers.flatMap((t) => (t.stream_id ? [t.stream_id] : []))
  );
  const streams = (optionalApiData(streamsResult, "streams") ?? []).filter(
    (s) => listened.has(s.id)
  );
  const types = optionalApiData(typesResult, "stream source types") ?? [];
  const servers = new Map(
    (optionalApiData(serversResult, "MCP servers") ?? []).map((s) => [s.id, s])
  );
  const own = streams.filter((s) => !isPlatformStream(s));
  const sources = await Promise.all(own.map((s) => listStreamSources(s.id)));
  const sourcesOf = new Map(
    own.map((stream, i) => [
      stream.id,
      (optionalApiData(sources[i], `sources of stream ${stream.id}`) ?? []).map(
        (source) =>
          sourceDisplay(
            source,
            sourceTypeBySlug(types, source.source_type),
            servers
          )
      ),
    ])
  );
  const out = new Map<string, TriggerFeed>(
    streams.map((stream) => [
      stream.id,
      {
        name: stream.name,
        platform: isPlatformStream(stream),
        channel: stream.source_types.some((slug) => {
          const type = sourceTypeBySlug(types, slug);
          return type ? isChannelType(type) : false;
        }),
        sources: sourcesOf.get(stream.id) ?? [],
      },
    ])
  );
  return out;
}

/** The triggers as their lists show them: named by their agent and by what
 * feeds their stream. */
export async function enrichTriggers(
  triggers: readonly TriggerResponse[],
  agentNames: ReadonlyMap<string, string>
) {
  const feeds = await triggerFeeds(triggers);
  return triggers.map((trigger) => {
    const feed = trigger.stream_id ? feeds.get(trigger.stream_id) : undefined;
    return {
      ...trigger,
      agent_name: agentNames.get(trigger.agent_id),
      stream_name: feed?.name,
      platform_stream: feed?.platform,
      channel: feed?.channel,
      sources: feed?.sources,
    };
  });
}
