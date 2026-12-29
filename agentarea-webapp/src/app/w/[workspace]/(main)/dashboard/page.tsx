import { Suspense } from "react";
import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { LayoutGrid } from "lucide-react";
import ContentBlock from "@/components/ContentBlock/ContentBlock";
import { Button } from "@/components/ui/button";
import WorkspaceLink from "@/components/WorkspaceLink";
import { Dashboard } from "./components/Dashboard";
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
        controls: !editing && (
          <Button asChild size="xs" variant="outline">
            <WorkspaceLink href="/dashboard?edit=1">
              <LayoutGrid />
              {t("edit")}
            </WorkspaceLink>
          </Button>
        ),
      }}
    >
      <Suspense key={String(editing)} fallback={<DashboardSkeleton />}>
        <Dashboard editing={editing} />
      </Suspense>
    </ContentBlock>
  );
}
