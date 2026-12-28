"use client";

import { useTranslations } from "next-intl";
import { Lock } from "lucide-react";
import EmptyState from "@/components/EmptyState";

/** Stands in for every page of a workspace whose billing refuses all runs. */
export default function WorkspaceLockedState({
  viewerIsPayer,
}: {
  viewerIsPayer: boolean;
}) {
  const t = useTranslations("Balance");

  return (
    <EmptyState
      title={t("lockedTitle")}
      description={t(viewerIsPayer ? "lockedPayer" : "lockedMember")}
      icons={[Lock]}
    />
  );
}
