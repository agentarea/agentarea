import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getFolderLink, getProject, listFolderPermissions } from "@/lib/api";
import { requireApiData } from "@/lib/server-resource";
import { loadWorkspaceMembers } from "../../../members/workspaceMembers";
import FolderAccess, { type PersonOption } from "./components/FolderAccess";
import FolderLinkPanel from "./components/FolderLinkPanel";

export const metadata: Metadata = {
  title: "Folder access",
};

interface Props {
  params: Promise<{ id: string }>;
}

export default async function ProjectAccessPage({ params }: Props) {
  const { id } = await params;
  const [projectRes, permissionsRes, members, linkRes] = await Promise.all([
    getProject(id),
    listFolderPermissions(id),
    loadWorkspaceMembers(),
    getFolderLink(id),
  ]);
  const project = requireApiData(projectRes, "project");
  if (!project.can_manage) notFound();
  const permissions = requireApiData(permissionsRes, "folder permissions");
  const { link } = requireApiData(linkRes, "folder link");

  // The workspace list is a convenience for the field: a caller who cannot
  // read it still adds people by email.
  const people: PersonOption[] = members.ok
    ? members.members.map((member) => ({
        id: member.user_id,
        name: member.display_name ?? null,
        email: member.email ?? null,
      }))
    : [];

  return (
    <div className="space-y-4 px-4 py-5">
      <FolderAccess
        projectId={project.id}
        permissions={permissions}
        people={people}
        apps={project.mcp_instances ?? []}
      />
      <FolderLinkPanel projectId={project.id} link={link ?? null} />
    </div>
  );
}
