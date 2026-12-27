"use client";

import { useTranslations } from "next-intl";
import ActiveFilters, { type ActiveFilter } from "@/components/ActiveFilters";
import SourceMark from "@/components/SourceMark";
import SourceTypeMark from "@/components/SourceTypeMark";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { EntityIcon } from "@/lib/entity-icons";
import { feedHref, type FeedState } from "@/lib/eventFeed";
import type { FeedSource } from "@/lib/sourceDisplay";
import { sourceTypeBySlug, type SourceType } from "@/lib/sourceTypes";
import { getEventProcessingStatusPresentation } from "@/lib/status";

const ICON = "h-3.5 w-3.5";

/**
 * The filters the feed is under, one chip each, drawn as the subheader draws
 * its option. The kind is left out: the search field above already shows it.
 * So are a stream and its source: the page is headed by them. The session and
 * the sender, set from a row's link, have no control in the subheader, so this
 * is where they show.
 */
export default function FeedActiveFilters({
  state,
  streams,
  sourceTypes,
  sources,
}: {
  state: FeedState;
  streams: { id: string; name: string }[];
  sourceTypes: SourceType[];
  sources: Record<string, FeedSource>;
}) {
  const t = useTranslations("EventsPage");
  const router = useWorkspaceRouter();
  const go = (patch: Partial<FeedState>) =>
    router.push(
      feedHref(state, { ...patch, event: undefined, before: undefined }),
      { scroll: false }
    );

  const filters: ActiveFilter[] = [];
  if (state.result) {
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
  const headed = streams.some((s) => s.id === state.stream);
  if (state.stream && !headed) {
    filters.push({
      id: "stream",
      label: t("list.stream"),
      value: t("list.unknownStream"),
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
  if (state.source && !headed) {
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
          router.push(feedHref({ stream: headed ? state.stream : undefined }), {
            scroll: false,
          })
        }
      />
    </div>
  );
}
