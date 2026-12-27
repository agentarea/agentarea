import { redirect } from "next/navigation";
import { getStreamEvent } from "@/lib/api";
import { feedHref, legacyStreamQuery, parseFeedState } from "@/lib/eventFeed";
import { requestWorkspacePath } from "@/lib/workspace-request";

/**
 * A stream is the workspace feed narrowed to it: a link to the stream's own
 * page lands there with its filters. The oldest links asked by `?outcome=` and
 * named their event by its sequence.
 */
export default async function StreamPage({
  params,
  searchParams,
}: {
  params: Promise<{ streamId: string }>;
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}) {
  const [{ streamId }, query] = await Promise.all([params, searchParams]);
  const state = { ...parseFeedState(query), stream: streamId };
  const legacy = legacyStreamQuery(query);
  if (!legacy) redirect(await requestWorkspacePath(feedHref(state)));
  const event =
    legacy.sequence === undefined
      ? undefined
      : (await getStreamEvent(streamId, legacy.sequence)).data?.event_id;
  redirect(
    await requestWorkspacePath(
      feedHref(state, {
        result: legacy.result ?? state.result,
        before: undefined,
        event,
      })
    )
  );
}
