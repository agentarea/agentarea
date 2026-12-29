import { Suspense } from "react";
import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock/ContentBlock";
import { Dashboard } from "./components/Dashboard";
import { DashboardEditor } from "./components/DashboardEditor";
import DashboardSkeleton from "./components/DashboardSkeleton";

export const metadata: Metadata = {
  title: "Dashboard",
};

export default async function DashboardPage({
  searchParams,
}: {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}) {
  const [t, { edit }] = await Promise.all([
    getTranslations("DashboardPage"),
    searchParams,
  ]);
  const editing = edit === "1";

  return (
    <ContentBlock
      header={{
        breadcrumb: [{ label: t("title") }],
      }}
      className={editing ? undefined : "!p-0"}
    >
      <Suspense key={String(editing)} fallback={<DashboardSkeleton />}>
        {editing ? <DashboardEditor /> : <Dashboard />}
      </Suspense>
    </ContentBlock>
  );
}
