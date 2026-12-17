import { Suspense } from "react";
import { InboxPageSkeleton } from "@/components/Inbox/InboxPageSkeleton";
import { AllInboxData } from "../../../inbox/AllInboxData";
import { allWorkspacePage } from "../workspaceControls";

/** One workspace's inbox, acted on in place without switching to it. */
export default async function AllWorkspaceInboxPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const { workspace, controls } = await allWorkspacePage(slug);

  return (
    <Suspense fallback={<InboxPageSkeleton />}>
      <AllInboxData
        workspace={{ slug: workspace.slug, name: workspace.name }}
        controls={controls}
      />
    </Suspense>
  );
}
