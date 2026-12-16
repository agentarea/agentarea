import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";
import { DashboardData } from "@/app/w/[workspace]/(main)/dashboard/components/DashboardData";
import DashboardSkeleton from "@/app/w/[workspace]/(main)/dashboard/components/DashboardSkeleton";
import { Button } from "@/components/ui/button";
import Link from "@/components/WorkspaceLink";
import { getWorkspaces } from "@/lib/workspace-context";
import { WORKSPACE_HOME, workspacePath } from "@/lib/workspace-routes";
import { AllWorkspacesPage } from "../../components/AllWorkspacesPage";

/** One workspace at a glance, as its own dashboard shows it. */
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
      fallback={<DashboardSkeleton />}
    >
      <DashboardData workspace={workspace.slug} />
    </AllWorkspacesPage>
  );
}
