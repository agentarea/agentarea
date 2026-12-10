import { getTranslations } from "next-intl/server";
import type { StreamResponse } from "@/api/client/types.gen";
import {
  listMCPServerInstances,
  listStreams,
  listStreamSources,
  listStreamSourceTypes,
} from "@/lib/api";
import { apiErrorMessage } from "@/lib/api-errors";
import { isPlatformStream, memberSourceTypes } from "@/lib/platformStream";
import { sourceDisplay, type SourceDisplay } from "@/lib/sourceDisplay";
import {
  sourceTypeBySlug,
  streamContinuesSessions,
  type SourceType,
} from "@/lib/sourceTypes";

/**
 * A stream a trigger can bind to: whether a trigger on it continues sessions
 * by default (on when a source feeding it is of a type that names the session
 * an event belongs to), and what feeds it, by type and as shown.
 */
export type StreamOption = StreamResponse & {
  continuesSessions: boolean;
  sourceTypes: string[];
  sources: SourceDisplay[];
};

/**
 * The streams a stream trigger can bind to and the services a new one can be
 * fed by, or why they could not be listed.
 */
export type StreamOptions = {
  items: StreamOption[];
  services: SourceType[];
  error: string | null;
};

export async function loadStreamOptions(
  failureLabel: string
): Promise<StreamOptions> {
  const [streams, types, servers, t] = await Promise.all([
    listStreams(),
    listStreamSourceTypes(),
    listMCPServerInstances(),
    getTranslations("EventsPage.streams"),
  ]);
  const none = { items: [], services: [] };
  if (!streams.data) {
    return { ...none, error: apiErrorMessage(streams, failureLabel) };
  }
  if (!types.data) {
    return { ...none, error: apiErrorMessage(types, failureLabel) };
  }
  if (!servers.data) {
    return { ...none, error: apiErrorMessage(servers, failureLabel) };
  }
  const catalog = types.data;
  const serverById = new Map(servers.data.map((s) => [s.id, s]));
  const sources = await Promise.all(
    streams.data.map((stream) => listStreamSources(stream.id))
  );
  const failed = sources.find((result) => !result.data);
  if (failed) {
    return { ...none, error: apiErrorMessage(failed, failureLabel) };
  }
  return {
    items: streams.data.map((stream, index) => {
      const own = sources[index].data ?? [];
      return {
        ...stream,
        name: isPlatformStream(stream) ? t("platformName") : stream.name,
        continuesSessions: streamContinuesSessions(
          catalog,
          own.map((source) => source.source_type)
        ),
        sourceTypes: own.flatMap((s) => (s.source_type ? [s.source_type] : [])),
        sources: own.map((source) =>
          sourceDisplay(
            source,
            sourceTypeBySlug(catalog, source.source_type),
            serverById
          )
        ),
      };
    }),
    services: memberSourceTypes(catalog),
    error: null,
  };
}
