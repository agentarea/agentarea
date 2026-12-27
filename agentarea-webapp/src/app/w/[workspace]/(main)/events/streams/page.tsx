import { redirect } from "next/navigation";
import { requestWorkspacePath } from "@/lib/workspace-request";

/** The streams sit beside the feed now: an old link lands there. */
export default async function StreamsPage() {
  redirect(await requestWorkspacePath("/events"));
}
