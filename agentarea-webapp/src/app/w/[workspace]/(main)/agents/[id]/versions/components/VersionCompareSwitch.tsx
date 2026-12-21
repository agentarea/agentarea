"use client";

import { useTranslations } from "next-intl";
import { CountSegmentedControl } from "@/components/ui/count-segmented-control";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";

/** What the picked version is compared with: the one before it, or the current one. */
export default function VersionCompareSwitch({
  path,
  number,
  againstCurrent,
}: {
  path: string;
  number: number;
  againstCurrent: boolean;
}) {
  const t = useTranslations("AgentsPage.versionsPage");
  const router = useWorkspaceRouter();
  return (
    <CountSegmentedControl
      value={againstCurrent ? "current" : "previous"}
      onChange={(value) =>
        router.replace(
          `${path}?v=${number}${value === "current" ? "&against=current" : ""}`,
          { scroll: false }
        )
      }
      items={[
        { value: "previous", label: t("againstPrevious") },
        { value: "current", label: t("againstCurrent") },
      ]}
    />
  );
}
