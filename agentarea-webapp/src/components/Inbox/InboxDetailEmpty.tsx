"use client";

import { useTranslations } from "next-intl";
import EmptyState from "@/components/EmptyState";
import InboxDetailScene from "@/components/illustrations/InboxDetailScene";

interface InboxDetailEmptyProps {
  pendingCount: number;
  onOpenNextPending: () => void;
}

/**
 * The reading pane with nothing selected. Quiet like Linear's — no card, no
 * border — with a scene of a row opening here to be answered, and it offers
 * the one useful next step: the next approval.
 */
export function InboxDetailEmpty({
  pendingCount,
  onOpenNextPending,
}: InboxDetailEmptyProps) {
  const t = useTranslations("InboxPage.detailEmpty");
  const hasPending = pendingCount > 0;

  return (
    <div className="flex h-full w-full items-center justify-center px-6">
      <EmptyState
        visual={<InboxDetailScene />}
        title={t("title")}
        description={
          hasPending ? t("pending", { count: pendingCount }) : t("clear")
        }
        action={
          hasPending
            ? { label: t("openNext"), onClick: onOpenNextPending }
            : undefined
        }
        className="max-w-[420px] border-0 bg-transparent p-6 shadow-none hover:bg-transparent dark:bg-transparent dark:hover:bg-transparent"
      />
    </div>
  );
}
