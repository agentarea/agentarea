"use client";

import { useTranslations } from "next-intl";
import {
  type FilterValue,
  type InboxCounts,
} from "@/app/w/[workspace]/(main)/inbox/components/inboxShared";
import EmptyState from "@/components/EmptyState";
import InboxScene from "@/components/illustrations/InboxScene";

interface InboxEmptyStateProps {
  filter: FilterValue;
  counts: InboxCounts;
}

export function InboxEmptyState({ filter, counts }: InboxEmptyStateProps) {
  const t = useTranslations("InboxPage.emptyList");

  // Approvals come from policies, so setting one up is the way to fill the
  // inbox; a filter that is empty while others are not offers them first.
  const setupApprovals = { label: t("setupApprovals"), href: "/policies" };
  const action =
    filter !== "all" && counts.all > 0
      ? { label: t("viewAll"), href: "/inbox" }
      : setupApprovals;

  return (
    <div className="flex h-full justify-center px-4 py-5">
      <div className="flex w-full flex-col gap-3">
        <EmptyState
          title={t(`${filter}.title`)}
          description={t(`${filter}.description`)}
          visual={<InboxScene />}
          hints={
            filter === "all"
              ? [
                  { text: t("hints.approve"), href: "/policies" },
                  { text: t("hints.answer") },
                  { text: t("hints.unblock") },
                ]
              : undefined
          }
          action={action}
          additionAction={{ label: t("taskHistory"), href: "/tasks" }}
        />
      </div>
    </div>
  );
}
