import { Suspense, type ReactNode } from "react";
import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock/ContentBlock";
import { Skeleton } from "@/components/ui/skeleton";

/** A page that reads every workspace: its header, then its content once it loads. */
export async function AllWorkspacesPage({
  title,
  controls,
  fallback = <RowsSkeleton />,
  children,
}: {
  title: string;
  controls?: ReactNode;
  /** What shows while the content loads; rows by default. */
  fallback?: ReactNode;
  children: ReactNode;
}) {
  const t = await getTranslations("AllWorkspacesPage");
  return (
    <ContentBlock
      header={{
        breadcrumb: [{ label: t("title") }, { label: title }],
        controls,
      }}
      className="overflow-y-auto p-0"
    >
      <Suspense fallback={fallback}>{children}</Suspense>
    </ContentBlock>
  );
}

/** Mirrors a DashboardRow group: a header, then status, title, agent and time per row. */
function RowsSkeleton() {
  return (
    <div aria-hidden="true">
      <div className="px-10 py-3">
        <Skeleton className="h-4 w-32" />
      </div>
      {Array.from({ length: 8 }).map((_, i) => (
        <div key={i} className="flex items-center gap-3 px-10 py-3">
          <Skeleton className="size-4 rounded-full" />
          <Skeleton className="h-4 flex-1" />
          <Skeleton className="h-4 w-[120px]" />
          <Skeleton className="h-4 w-[72px]" />
        </div>
      ))}
    </div>
  );
}
