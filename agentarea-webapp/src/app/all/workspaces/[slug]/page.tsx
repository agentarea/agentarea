import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";
import { Button } from "@/components/ui/button";
import Link from "@/components/WorkspaceLink";
import { getWorkspaces } from "@/lib/workspace-context";
import { WORKSPACE_HOME, workspacePath } from "@/lib/workspace-routes";
import { WorkspaceSummary } from "../../components/AllWorkspacesLists";
import { AllWorkspacesPage } from "../../components/AllWorkspacesPage";

export default async function AllWorkspaceSummaryPage({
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
    <AllWorkspacesPage
      title={workspace.name}
      controls={
        <Button size="sm" variant="outline" asChild>
          <Link href={workspacePath(workspace.slug, WORKSPACE_HOME)}>
            {t("openWorkspace")}
          </Link>
        </Button>
      }
    >
      <WorkspaceSummary slug={workspace.slug} />
    </AllWorkspacesPage>
  );
}
