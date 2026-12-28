import { Suspense } from "react";
import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock/ContentBlock";
import { PinnedTiles } from "@/components/PinnedTiles/PinnedTiles";
import { DashboardData } from "./components/DashboardData";
import DashboardSkeleton from "./components/DashboardSkeleton";

export const metadata: Metadata = {
  title: "Dashboard",
};

export default async function DashboardPage() {
  const t = await getTranslations("DashboardPage");

  return (
    <ContentBlock
      header={{
        breadcrumb: [{ label: t("title") }],
      }}
      className="!p-0"
    >
      <Suspense fallback={null}>
        <PinnedTiles place="dashboard" className="px-10 pt-6" />
      </Suspense>
      <Suspense fallback={<DashboardSkeleton />}>
        <DashboardData />
      </Suspense>
    </ContentBlock>
  );
}
