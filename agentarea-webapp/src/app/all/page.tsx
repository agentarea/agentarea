import { redirect } from "next/navigation";
import { ALL_WORKSPACES_PATH } from "@/lib/workspace-routes";

export default function AllWorkspacesPage() {
  redirect(`${ALL_WORKSPACES_PATH}/overview`);
}
