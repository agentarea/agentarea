import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";
import { Button } from "@/components/ui/button";
import Link from "@/components/WorkspaceLink";
import { getWorkspaces } from "@/lib/workspace-context";
import { WORKSPACE_HOME, workspacePath } from "@/lib/workspace-routes";
import { WorkspaceSections } from "./WorkspaceSections";

/** The workspace a page under All names, and its header controls. */
export async function allWorkspacePage(slug: string) {
  const [t, workspaces] = await Promise.all([
    getTranslations("AllWorkspacesPage"),
    getWorkspaces(),
  ]);
  const workspace = workspaces.find((w) => w.slug === slug);
  if (!workspace) notFound();

  const controls = (
    <div className="flex items-center gap-2">
      <WorkspaceSections slug={workspace.slug} />
      <Button size="sm" variant="outline" asChild>
        <Link href={workspacePath(workspace.slug, WORKSPACE_HOME)}>
          {t("openWorkspace")}
        </Link>
      </Button>
    </div>
  );
  return { workspace, controls };
}
