import { Suspense } from "react";
import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";
import ContentBlock from "@/components/ContentBlock/ContentBlock";
import { ViewModeTabs } from "@/components/HeaderTabs";
import SearchInput from "@/components/SearchInput";
import SubheaderToolbar from "@/components/SubheaderToolbar";
import { getAllTasks } from "@/lib/api";
import { ATTENTION_FILTER, statusesForFilter } from "@/lib/taskStatusFilter";
import { readUiPrefs } from "@/lib/ui-prefs-server";
import { TasksData } from "./components/TasksData";
import TasksSectionTabs from "./components/TasksSectionTabs";
import TasksSkeleton from "./components/TasksSkeleton";
import TasksStatusFilter from "./components/TasksStatusFilter";

export const metadata: Metadata = {
  title: "Tasks",
};

interface TasksPageProps {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}

export default async function TasksPage({ searchParams }: TasksPageProps) {
  const t = await getTranslations("TasksPage");
  const resolvedSearchParams = await searchParams;
  const searchQuery =
    typeof resolvedSearchParams.search === "string"
      ? resolvedSearchParams.search
      : "";
  // Set by the "Started by" cell, which links to that person's tasks.
  const creator =
    typeof resolvedSearchParams.creator === "string"
      ? resolvedSearchParams.creator
      : "";
  const rawStatus = resolvedSearchParams.status;
  const statuses =
    rawStatus === undefined
      ? []
      : typeof rawStatus === "string"
        ? statusesForFilter(rawStatus)
        : null;
  if (statuses === null) notFound();

  // A count, not a page: the tab says how many wait on a person.
  const attention = await getAllTasks({
    status: statusesForFilter(ATTENTION_FILTER) ?? [],
    limit: 100,
  }).catch(() => null);
  const attentionCount = attention?.data?.length ?? null;

  // Read tab from URL, else the remembered view
  const uiPrefs = await readUiPrefs();
  const cookieTab = uiPrefs.views["tab_tasks"];
  const tab =
    typeof resolvedSearchParams.tab === "string"
      ? resolvedSearchParams.tab
      : cookieTab || "table";

  const skeletonColumns = [
    { header: t("description"), barClassName: "h-4 w-48" },
    { header: t("agent"), barClassName: "h-4 w-28" },
    { header: t("statusLabel"), barClassName: "h-5 w-20 rounded-full" },
    { header: t("source"), barClassName: "h-4 w-24" },
    { header: t("cost"), barClassName: "h-4 w-12" },
    { header: t("created"), barClassName: "h-8 w-24" },
  ];

  return (
    <ContentBlock
      header={{
        breadcrumb: [{ label: t("title") }],
      }}
      subheader={
        <SubheaderToolbar
          categories={<TasksSectionTabs attentionCount={attentionCount} />}
          search={<SearchInput urlParamName="search" urlPath="/tasks" />}
          controls={
            <>
              <TasksStatusFilter />
              <ViewModeTabs currentTab={tab} defaultTab="table" />
            </>
          }
        />
      }
    >
      <Suspense
        key={`${searchQuery}-${creator}-${statuses.join(",")}-${tab}`}
        fallback={<TasksSkeleton viewMode={tab} columns={skeletonColumns} />}
      >
        <TasksData
          query={{ search: searchQuery, creator, statuses }}
          viewMode={tab}
        />
      </Suspense>
    </ContentBlock>
  );
}
