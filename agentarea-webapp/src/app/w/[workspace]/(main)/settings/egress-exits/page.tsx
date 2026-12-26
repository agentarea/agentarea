import { redirect } from "next/navigation";
import { workspacePath } from "@/lib/workspace-routes";

/** The page moved to Infrastructure, next to the machines. */
export default async function EgressExitsRedirect({
  params,
}: {
  params: Promise<{ workspace: string }>;
}) {
  const { workspace } = await params;
  redirect(workspacePath(workspace, "/infrastructure/egress-exits"));
}
