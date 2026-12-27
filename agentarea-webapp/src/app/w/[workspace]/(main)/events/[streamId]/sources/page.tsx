import { redirect } from "next/navigation";
import { streamFeedHref } from "@/lib/eventFeed";
import { requestWorkspacePath } from "@/lib/workspace-request";

/** The sources open from the stream's feed now: an old link lands there. */
export default async function StreamSourcesPage({
  params,
}: {
  params: Promise<{ streamId: string }>;
}) {
  const { streamId } = await params;
  redirect(await requestWorkspacePath(streamFeedHref(streamId)));
}
