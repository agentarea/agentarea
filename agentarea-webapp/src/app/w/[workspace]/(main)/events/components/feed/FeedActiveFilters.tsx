"use client";

import { useTranslations } from "next-intl";
import ActiveFilters, { type ActiveFilter } from "@/components/ActiveFilters";
import SourceMark from "@/components/SourceMark";
import SourceTypeMark from "@/components/SourceTypeMark";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { EntityIcon } from "@/lib/entity-icons";
import type { FeedState } from "@/lib/eventFeed";
import type { FeedSource } from "@/lib/sourceDisplay";
import { sourceTypeBySlug, type SourceType } from "@/lib/sourceTypes";
import { getEventProcessingStatusPresentation } from "@/lib/status";
import { useFeedHref } from "./FeedPath";

const ICON = "h-3.5 w-3.5";

/**
 * The filters the feed is under, one chip each (a source each), drawn as the
 * subheader draws its option. The kind is left out: the search field above
 * already shows it. The session and the sender, set from a row's link, have
 * no control in the subheader, so this is where they show.
 */
export default function FeedActiveFilters({
  state,
  streams,
  platformStreams,
  sourceTypes,
  sources,
  inToolbar = [],
}: {
  state: FeedState;
  /** Filters whose value the toolbar's own button shows: no chip for them. */
  inToolbar?: (keyof FeedState)[];
  streams: { id: string; name: string }[];
  platformStreams: string[];
  sourceTypes: SourceType[];
  sources: Record<string, FeedSource>;
}) {
  const t = useTranslations("EventsPage");
  const router = useWorkspaceRouter();
  const feedHref = useFeedHref();
  const go = (patch: Partial<FeedState>) =>
    router.push(
      feedHref(state, { ...patch, event: undefined, before: undefined }),
      { scroll: false }
    );

  const filters: ActiveFilter[] = [];
  if (state.result && !inToolbar.includes("result")) {
    const presentation = getEventProcessingStatusPresentation(state.result);
    filters.push({
      id: "result",
      label: t("list.result"),
      value: t(`result.${presentation.labelKey}`),
      icon: (
        <StatusIndicator
          size="sm"
          kind={presentation.kind}
          aria-hidden="true"
        />
      ),
      onRemove: () => go({ result: undefined }),
    });
  }
  if (state.stream) {
    const stream = streams.find((s) => s.id === state.stream);
    filters.push({
      id: "stream",
      label: t("list.stream"),
      value: platformStreams.includes(state.stream)
        ? t("streams.platformName")
        : (stream?.name ?? t("list.unknownStream")),
      icon: <EntityIcon kind="stream" className={ICON} />,
      onRemove: () => go({ stream: undefined }),
    });
  }
  if (state.source_type) {
    const slug = state.source_type;
    const type = sourceTypeBySlug(sourceTypes, slug);
    filters.push({
      id: "source_type",
      label: t("list.provider"),
      value: type?.name ?? slug,
      icon: <SourceTypeMark type={type} slug={slug} inline className={ICON} />,
      onRemove: () => go({ source_type: undefined }),
    });
  }
  if (state.source && !inToolbar.includes("source")) {
    const source = sources[state.source];
    filters.push({
      id: "source",
      label: t("list.provider"),
      value: source?.name ?? t("list.unknownSource"),
      icon: source && (
        <SourceMark
          identity={source.identity}
          hueKey={source.name}
          inline
          className={ICON}
        />
      ),
      onRemove: () => go({ source: undefined }),
    });
  }
  const mono = [
    ["session", t("list.session"), state.session],
    ["sender", t("list.sender"), state.sender],
  ] as const;
  for (const [key, label, value] of mono) {
    if (!value) continue;
    filters.push({
      id: key,
      label,
      value: <span className="font-mono">{value}</span>,
      onRemove: () => go({ [key]: undefined }),
    });
  }

  return (
    <div className="-mt-2 mb-3 empty:hidden">
      <ActiveFilters
        filters={filters}
        onClearAll={() =>
          router.push(feedHref({ origin: state.origin }), { scroll: false })
        }
      />
    </div>
  );
}
