import { getTranslations } from "next-intl/server";
import { TableSkeleton } from "@/components/Skeleton";
import InfrastructureBlock from "../InfrastructureBlock";

// Keeps the real header; the table is skeletoned in the shape MachinesClient draws.
export default async function MachinesLoading() {
  const t = await getTranslations("Infrastructure.machines.table");

  return (
    <InfrastructureBlock section="machines">
      <TableSkeleton
        rows={3}
        columns={[
          { header: t("name"), barClassName: "h-4 w-32" },
          {
            header: t("status"),
            headerClassName: "w-[220px]",
            barClassName: "h-4 w-20",
          },
          { header: t("runs"), barClassName: "h-4 w-28" },
          { header: t("uses"), barClassName: "h-4 w-40" },
          { header: "", headerClassName: "w-0", barClassName: "hidden" },
        ]}
      />
    </InfrastructureBlock>
  );
}
