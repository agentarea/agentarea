"use client";

import { useTranslations } from "next-intl";
import EmptyState from "@/components/EmptyState";
import EventsScene from "@/components/illustrations/EventsScene";
import { feedHref, type FeedState } from "@/lib/eventFeed";

/** The feed with no rows: nothing happened yet, or nothing under the filters. */
export default function FeedEmptyState({ state }: { state: FeedState }) {
  const t = useTranslations("EventsPage.list");
  const tFeed = useTranslations("EventsPage.feed");
  const filtered = Boolean(
    state.source_type ||
      state.source ||
      state.kind ||
      state.result ||
      state.session ||
      state.sender
  );
  if (filtered) {
    return (
      <EmptyState
        variant="noMatches"
        title={t("noneMatchingTitle")}
        description={t("noneMatching")}
        action={{
          label: t("clear"),
          href: feedHref({ stream: state.stream }),
        }}
      />
    );
  }
  return (
    <EmptyState
      title={t("emptyTitle")}
      description={state.stream ? tFeed("empty") : t("empty")}
      visual={<EventsScene />}
    />
  );
}
