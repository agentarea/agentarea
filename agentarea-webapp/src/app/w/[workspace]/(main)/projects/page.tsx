import { Suspense } from "react";
import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock";
import SearchInput from "@/components/SearchInput";
import SubheaderToolbar from "@/components/SubheaderToolbar";
import { getViewerCapabilities } from "@/lib/workspace-context";
import CreateProjectButton from "./components/CreateProjectButton";
import ProjectsContent from "./components/ProjectsContent";
import ProjectsSkeleton from "./components/ProjectsSkeleton";

export const metadata: Metadata = {
  title: "Projects",
};

interface ProjectsPageProps {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}

export default async function ProjectsPage({
  searchParams,
}: ProjectsPageProps) {
  const [t, { access }] = await Promise.all([
    getTranslations("ProjectsPage"),
    getViewerCapabilities(),
  ]);
  const resolvedSearchParams = await searchParams;
  const searchQuery =
    typeof resolvedSearchParams.search === "string"
      ? resolvedSearchParams.search
      : "";

  return (
    <ContentBlock
      header={{
        breadcrumb: [{ label: t("title") }],
        controls: access === "selected" ? undefined : <CreateProjectButton />,
      }}
      subheader={
        <SubheaderToolbar
          search={
            <SearchInput
              urlParamName="search"
              urlPath="/projects"
              placeholder={t("searchPlaceholder")}
            />
          }
        />
      }
    >
      <Suspense
        key={searchQuery}
        fallback={<ProjectsSkeleton viewMode="table" />}
      >
        <ProjectsContent
          searchQuery={searchQuery}
          canCreate={access !== "selected"}
        />
      </Suspense>
    </ContentBlock>
  );
}
