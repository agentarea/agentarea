import { redirect } from "next/navigation";
import { requestWorkspacePath } from "@/lib/workspace-request";

/** The sources sit beside the stream's events now: an old link lands there. */
export default async function StreamSourcesPage({
  params,
}: {
  params: Promise<{ streamId: string }>;
}) {
  const { streamId } = await params;
  redirect(await requestWorkspacePath(`/events/${streamId}`));
}
