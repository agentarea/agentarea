import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock/ContentBlock";
import { getProject } from "@/lib/api";
import { requireApiData } from "@/lib/server-resource";
import { ProjectAccessProvider } from "./components/ProjectAccess";
import ProjectHeaderControls from "./components/ProjectHeaderControls";
import ProjectHeaderTabs from "./components/ProjectHeaderTabs";

interface Props {
  params: Promise<{ id: string }>;
  children: React.ReactNode;
}

export default async function ProjectLayout({ params, children }: Props) {
  const { id } = await params;
  const projectResponse = await getProject(id);
  const t = await getTranslations("ProjectsPage");

  const project = requireApiData(projectResponse, "project");

  const access = {
    canWrite: project.can_write ?? false,
    canManage: project.can_manage ?? false,
  };

  return (
    <ProjectAccessProvider access={access}>
      <ContentBlock
        header={{
          breadcrumb: [
            { label: t("title"), href: "/projects" },
            { label: project.name, href: `/projects/${project.id}` },
          ],
          controls: access.canWrite ? (
            <ProjectHeaderControls projectName={project.name} />
          ) : undefined,
        }}
        className="p-0"
        subheader={<ProjectHeaderTabs projectId={project.id} {...access} />}
      >
        {children}
      </ContentBlock>
    </ProjectAccessProvider>
  );
}
