import { DashboardData } from "@/app/w/[workspace]/(main)/dashboard/components/DashboardData";
import DashboardSkeleton from "@/app/w/[workspace]/(main)/dashboard/components/DashboardSkeleton";
import { AllWorkspacesPage } from "../../components/AllWorkspacesPage";
import { allWorkspacePage } from "./workspaceControls";

/** One workspace at a glance, as its own dashboard shows it. */
export default async function AllWorkspaceSummaryPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  const { workspace, controls } = await allWorkspacePage(slug);

  return (
    <AllWorkspacesPage
      title={workspace.name}
      controls={controls}
      fallback={<DashboardSkeleton />}
    >
      <DashboardData workspace={workspace.slug} />
    </AllWorkspacesPage>
  );
}
