"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { useSearchParams } from "next/navigation";
import { Cpu, Globe, Layers, Shapes, SlidersHorizontal } from "lucide-react";
import SearchInput from "@/components/SearchInput";
import SourceMark from "@/components/SourceMark";
import SourceTypeMark from "@/components/SourceTypeMark";
import SubheaderToolbar from "@/components/SubheaderToolbar";
import ToolbarSelect, {
  type ToolbarSelectProps,
} from "@/components/ToolbarSelect";
import {
  MenuRow,
  MenuSectionLabel,
  MenuSeparator,
} from "@/components/ui/menu-row";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { ToolbarButton } from "@/components/ui/toolbar";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { EntityIcon } from "@/lib/entity-icons";
import {
  FEED_ORIGINS,
  feedOrigin,
  originPatch,
  parseFeedState,
  PLATFORM_SOURCE_TYPE,
  type FeedOrigin,
  type FeedState,
} from "@/lib/eventFeed";
import type { FeedSource } from "@/lib/sourceDisplay";
import { sourceTypeBySlug, type SourceType } from "@/lib/sourceTypes";
import EventsSectionTabs from "../EventsSectionTabs";
import { useFeedHref, useFeedPath } from "./FeedPath";
import { useResultFilter } from "./useResultFilter";

const ALL = "all";
const ICON = "h-3.5 w-3.5";

type Filter = Pick<
  ToolbarSelectProps<string>,
  "label" | "groups" | "value" | "onChange"
> & {
  /** The value that filters nothing; `all` unless said. */
  idle?: string;
};

const ORIGIN_ICON: Record<FeedOrigin, typeof Globe> = {
  all: Layers,
  outside: Globe,
  platform: Cpu,
};

/** The feed's filters in one menu, a section each: the subheader when the selects do not fit. */
function FiltersMenu({ filters }: { filters: Filter[] }) {
  const t = useTranslations("EventsPage.list");
  const [open, setOpen] = useState(false);
  const active = filters.filter(
    (filter) => filter.value !== (filter.idle ?? ALL)
  ).length;
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <ToolbarButton
          active={open}
          aria-label={t("filters")}
          className="feed-filters-menu"
        >
          <SlidersHorizontal className="h-3.5 w-3.5 text-muted-foreground" />
          {/* Icon-only on a phone, as DisplayMenu. */}
          <span className="max-sm:sr-only">{t("filters")}</span>
          {active > 0 && (
            <span className="rounded-full bg-muted px-[7px] text-[11.5px] leading-[17px] tabular-nums text-muted-foreground">
              {active}
            </span>
          )}
        </ToolbarButton>
      </PopoverTrigger>
      <PopoverContent
        align="end"
        className="max-h-[var(--radix-popover-content-available-height)] w-64 overflow-y-auto p-1.5"
      >
        {filters.map((filter, index) => (
          <div key={filter.label}>
            {index > 0 && <MenuSeparator />}
            <MenuSectionLabel>{filter.label}</MenuSectionLabel>
            {filter.groups
              .flatMap((group) =>
                Array.isArray(group) ? group : group.options
              )
              .map((option) => (
                <MenuRow
                  key={option.value}
                  icon={option.icon}
                  label={option.label}
                  selected={option.value === filter.value}
                  onClick={() => {
                    setOpen(false);
                    if (option.value !== filter.value) {
                      filter.onChange(option.value);
                    }
                  }}
                />
              ))}
          </div>
        ))}
      </PopoverContent>
    </Popover>
  );
}

/**
 * The feed's subheader: the section switch, the kind search, then whose
 * events (every one's, from outside only, the platform's alone), result,
 * stream and source. Every
 * choice is a URL, so a view can be shared; it reads the view from the URL
 * itself, so it stays mounted while the rows below reload.
 */
export default function FeedToolbar({
  streams,
  platformStreams,
  sourceTypes,
  sources,
}: {
  streams: { id: string; name: string }[];
  platformStreams: string[];
  sourceTypes: SourceType[];
  /** Every source of the workspace's own streams, by its id. */
  sources: Record<string, FeedSource>;
}) {
  const t = useTranslations("EventsPage");
  const router = useWorkspaceRouter();
  const searchParams = useSearchParams();
  const state = parseFeedState(Object.fromEntries(searchParams));
  // The sources the view can narrow to: those of the picked stream, or of
  // every stream, by name. The stream is named beside a source only when
  // they are not all of one.
  const sourceChoices = Object.entries(sources)
    .filter(([, source]) => !state.stream || source.streamId === state.stream)
    .sort((a, b) => a[1].name.localeCompare(b[1].name));
  const streamNameOf = (id: string) =>
    streams.find((stream) => stream.id === id)?.name;
  const feedPath = useFeedPath();
  const feedHref = useFeedHref();
  const go = (patch: Partial<FeedState>) =>
    router.push(
      feedHref(state, { ...patch, event: undefined, before: undefined }),
      { scroll: false }
    );
  // Picking a source or a stream from the platform-only view leaves it for
  // every one's events: the source or the stream is then the filter.
  const leavePlatformOnly = (): Partial<FeedState> =>
    state.origin === "platform" ? { origin: undefined } : {};

  const outsideStreams = streams.filter(
    (stream) => !platformStreams.includes(stream.id)
  );

  const resultFilter = useResultFilter(state, go);
  const filters: Filter[] = [
    {
      label: t("toolbar.origin"),
      idle: "all",
      groups: [
        FEED_ORIGINS.map((origin) => {
          const Icon = ORIGIN_ICON[origin];
          return {
            value: origin,
            label: t(`toolbar.origins.${origin}`),
            // "Outside and platform" is every event: the button says so in
            // fewer words, the row keeps the name that explains it.
            ...(origin === "all" && {
              triggerLabel: t("toolbar.allEvents"),
            }),
            icon: <Icon className={ICON} />,
          };
        }),
      ],
      value: feedOrigin(state, platformStreams),
      onChange: (value) => {
        const origin = FEED_ORIGINS.find((o) => o === value);
        if (origin) go(originPatch(state, platformStreams, origin));
      },
    },
    resultFilter,
  ];
  // A workspace with no stream of its own has nothing to pick here: no
  // dropdown with a lone "All".
  if (outsideStreams.length > 0) {
    filters.push({
      label: t("list.stream"),
      groups: [
        [
          {
            value: ALL,
            label: t("list.all"),
            triggerLabel: t("list.stream"),
            icon: <EntityIcon kind="stream" className={ICON} />,
          },
        ],
        // The platform's stream is "Origin: platform only", not a stream to
        // pick here: two controls for one thing would argue.
        outsideStreams.map((stream) => ({
          value: stream.id,
          label: <span className="truncate">{stream.name}</span>,
          icon: <EntityIcon kind="stream" className={ICON} />,
        })),
      ],
      value: state.stream ?? ALL,
      onChange: (value) =>
        go({
          stream: value === ALL ? undefined : value,
          // A source of another stream would leave the view empty.
          source:
            state.source &&
            (value === ALL || sources[state.source]?.streamId === value)
              ? state.source
              : undefined,
          ...leavePlatformOnly(),
        }),
    });
  }
  // A link from before sources were picked one by one names a type: it is
  // kept as the pick until another is made.
  const legacyType =
    state.source_type && state.source_type !== PLATFORM_SOURCE_TYPE
      ? state.source_type
      : null;
  const legacy = legacyType
    ? sourceTypeBySlug(sourceTypes, legacyType)
    : undefined;
  filters.push({
    label: t("list.provider"),
    groups: [
      [
        {
          value: ALL,
          label: t("list.all"),
          triggerLabel: t("list.provider"),
          icon: <Shapes className={ICON} />,
        },
        ...(legacyType
          ? [
              {
                value: `type:${legacyType}`,
                label: legacy?.name ?? legacyType,
                icon: (
                  <SourceTypeMark
                    type={legacy}
                    slug={legacyType}
                    inline
                    className={ICON}
                  />
                ),
              },
            ]
          : []),
      ],
      sourceChoices.map(([id, source]) => ({
        value: id,
        label: (
          <span className="flex min-w-0 items-center gap-3">
            <span className="flex-1 truncate">{source.name}</span>
            {!state.stream && (
              <span className="max-w-[40%] truncate text-xs text-muted-foreground">
                {streamNameOf(source.streamId)}
              </span>
            )}
          </span>
        ),
        triggerLabel: source.name,
        icon: (
          <SourceMark
            identity={source.identity}
            hueKey={source.name}
            inline
            className={ICON}
          />
        ),
      })),
    ],
    value:
      state.source ?? (legacyType ? `type:${legacyType}` : undefined) ?? ALL,
    onChange: (value) => {
      if (value.startsWith("type:")) return;
      go({
        source: value === ALL ? undefined : value,
        source_type: undefined,
        ...leavePlatformOnly(),
      });
    },
  });

  return (
    // The subheader's own width decides whether the selects fit (globals.css,
    // `feed-toolbar`), not the screen's: the sidebar takes its share.
    <div className="feed-toolbar-cq flex h-full w-full min-w-0 flex-1">
      <SubheaderToolbar
        categories={<EventsSectionTabs />}
        search={
          <SearchInput
            urlParamName="kind"
            urlPath={feedPath.base}
            resetParamNames={["event", "before"]}
            placeholder={t("toolbar.kindPlaceholder")}
          />
        }
        controls={
          <>
            {/* The four selects while the subheader has room for them beside
              the section tabs and the search; the menu below otherwise. */}
            <div className="feed-filters-inline items-center gap-1">
              {filters.map((filter) => (
                <ToolbarSelect<string> key={filter.label} {...filter} />
              ))}
            </div>
            <FiltersMenu filters={filters} />
          </>
        }
      />
    </div>
  );
}
