import { redirect } from "next/navigation";
import { getLandingWorkspacePath } from "@/lib/workspace-context";
import { WORKSPACE_HOME } from "@/lib/workspace-routes";

export const dynamic = "force-dynamic";

/** Kratos returns here after sign-in (`default_browser_return_url`). */
export default async function SignedInLanding() {
  redirect(await getLandingWorkspacePath(WORKSPACE_HOME));
}
