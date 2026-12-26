import { getTranslations } from "next-intl/server";
import { TableSkeleton } from "@/components/Skeleton";
import InfrastructureBlock from "../InfrastructureBlock";

// Shown while the page reads the exits. Keeps the real header; the table
// is skeletoned in the shape EgressExitsClient draws.
export default async function EgressExitsLoading() {
  const t = await getTranslations("EgressExits");

  return (
    <InfrastructureBlock section="egressExits">
      <TableSkeleton
        rows={4}
        columns={[
          { header: t("table.name"), barClassName: "h-4 w-32" },
          { header: t("table.proxy"), barClassName: "h-4 w-48" },
          {
            header: t("table.credentials"),
            headerClassName: "w-[200px]",
            barClassName: "h-4 w-20",
          },
          { header: "", headerClassName: "w-0", barClassName: "hidden" },
        ]}
      />
    </InfrastructureBlock>
  );
}
