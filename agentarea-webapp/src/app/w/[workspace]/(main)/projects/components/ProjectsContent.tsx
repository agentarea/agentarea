import { getFormatter, getTranslations } from "next-intl/server";
import EmptyState from "@/components/EmptyState";
import { listProjects } from "@/lib/api";
import { folderRows } from "./folder-tree";
import { ProjectsEmptyState } from "./ProjectsEmptyState";
import ProjectsTree, { type FolderTreeRow } from "./ProjectsTree";

interface ProjectsContentProps {
  searchQuery?: string;
  canCreate?: boolean;
}

/** Every folder the caller reaches, each subfolder under its parent. */
export default async function ProjectsContent({
  searchQuery = "",
  canCreate = true,
}: ProjectsContentProps) {
  const [t, format] = await Promise.all([
    getTranslations("ProjectsPage"),
    getFormatter(),
  ]);
  const { data: projects = [] } = await listProjects();

  if (projects.length === 0) {
    return <ProjectsEmptyState canCreate={canCreate} />;
  }

  const now = new Date();
  const rows: FolderTreeRow[] = folderRows(projects, searchQuery).map(
    (row) => ({
      id: row.folder.id,
      name: row.folder.name,
      description: row.folder.description,
      depth: row.depth,
      children: row.children,
      activity: row.activity
        ? format.relativeTime(new Date(row.activity), now)
        : null,
    })
  );

  if (rows.length === 0) {
    return (
      <EmptyState
        title={t("noMatchTitle")}
        description={t("noMatchDescription", { query: searchQuery })}
        variant="noMatches"
        action={{ label: t("clearSearch"), href: "/projects" }}
      />
    );
  }

  return <ProjectsTree rows={rows} searching={Boolean(searchQuery.trim())} />;
}
