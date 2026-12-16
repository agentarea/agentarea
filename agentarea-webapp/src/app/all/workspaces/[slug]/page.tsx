import { Suspense } from "react";
import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";
import { InboxPageSkeleton } from "@/components/Inbox/InboxPageSkeleton";
import { Button } from "@/components/ui/button";
import Link from "@/components/WorkspaceLink";
import { getWorkspaces } from "@/lib/workspace-context";
import { WORKSPACE_HOME, workspacePath } from "@/lib/workspace-routes";
import { AllInboxData } from "../../inbox/AllInboxData";

/** One workspace's inbox, acted on in place without switching to it. */
export default async function AllWorkspaceInboxPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const [t, workspaces] = await Promise.all([
    getTranslations("AllWorkspacesPage"),
    getWorkspaces(),
  ]);
  const workspace = workspaces.find((w) => w.slug === slug);
  if (!workspace) notFound();

  return (
    <Suspense fallback={<InboxPageSkeleton />}>
      <AllInboxData
        workspace={{ slug: workspace.slug, name: workspace.name }}
        controls={
          <Button size="sm" variant="outline" asChild>
            <Link href={workspacePath(workspace.slug, WORKSPACE_HOME)}>
              {t("openWorkspace")}
            </Link>
          </Button>
        }
      />
    </Suspense>
  );
}
