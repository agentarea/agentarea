import { getTranslations } from "next-intl/server";
import ContentBlock from "@/components/ContentBlock";
import { TableSkeleton } from "@/components/Skeleton";

// ProcessorsTable's columns.
export default async function Loading() {
  const t = await getTranslations("EventsPage");
  return (
    <ContentBlock
      header={{
        breadcrumb: [
          { label: t("title"), href: "/events" },
          { label: t("streamPage.processors") },
        ],
      }}
    >
      <TableSkeleton
        rows={2}
        columns={[
          { header: t("processors.writesTo"), barClassName: "h-4 w-40" },
          {
            header: t("streamPage.takes"),
            headerClassName: "w-[260px]",
            barClassName: "h-3.5 w-32",
          },
          {
            header: t("streams.created"),
            headerClassName: "w-[140px]",
            barClassName: "h-3.5 w-20",
          },
        ]}
      />
    </ContentBlock>
  );
}
