import { listAgents } from "@/lib/api";
import type { FeedState } from "@/lib/eventFeed";
import type { FeedSource } from "@/lib/sourceDisplay";
import type { SourceType } from "@/lib/sourceTypes";
import { feedPage } from "./feedData";
import FeedList from "./FeedList";

/** The rows of the feed: the first page of it under the view's filters. */
export default async function FeedContent({
  state,
  streams,
  sourceTypes,
  sources,
}: {
  state: FeedState;
  streams: { id: string; name: string }[];
  sourceTypes: SourceType[];
  /** Each source by its id: an event names the site or channel it came from. */
  sources: Record<string, FeedSource>;
}) {
  const [page, agentsResult] = await Promise.all([
    feedPage(state),
    listAgents(),
  ]);
  const agents = (agentsResult.data ?? []).map((a) => ({
    id: a.id,
    name: a.name,
  }));
  return (
    <FeedList
      initial={page.events}
      nextBefore={page.next_before ?? null}
      state={state}
      streams={streams}
      sourceTypes={sourceTypes}
      sources={sources}
      agents={agents}
    />
  );
}
