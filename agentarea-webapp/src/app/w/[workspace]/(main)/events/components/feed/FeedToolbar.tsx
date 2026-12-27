"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { useSearchParams } from "next/navigation";
import { Shapes, SlidersHorizontal } from "lucide-react";
import SearchInput from "@/components/SearchInput";
import SourceMark from "@/components/SourceMark";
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
import { feedHref, parseFeedState, type FeedState } from "@/lib/eventFeed";
import type { FeedSource } from "@/lib/sourceDisplay";
import { useResultFilter } from "./useResultFilter";

const ALL = "all";
const ICON = "h-3.5 w-3.5";

type Filter = Pick<
  ToolbarSelectProps<string>,
  "label" | "groups" | "value" | "onChange"
>;

/** The feed's filters in one menu, a section each: the subheader when the selects do not fit. */
function FiltersMenu({ filters }: { filters: Filter[] }) {
  const t = useTranslations("EventsPage.list");
  const [open, setOpen] = useState(false);
  const active = filters.filter((filter) => filter.value !== ALL).length;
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
            <span className="rounded-full bg-muted px-[7px] text-caption tabular-nums text-muted-foreground">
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
 * The feed's subheader: the kind search and the result. Streams and sources
 * are chosen beside the feed; where the screen is too narrow for that, in the
 * menu here. Every choice is a URL, so a view can be shared; it reads the view
 * from the URL itself, so it stays mounted while the rows below reload.
 */
export default function FeedToolbar({
  streams,
  sources,
}: {
  streams: { id: string; name: string }[];
  /** Every source shown, by its id. */
  sources: Record<string, FeedSource>;
}) {
  const t = useTranslations("EventsPage");
  const router = useWorkspaceRouter();
  const searchParams = useSearchParams();
  const state = parseFeedState(Object.fromEntries(searchParams));
  const go = (patch: Partial<FeedState>) =>
    router.push(
      feedHref(state, { ...patch, event: undefined, before: undefined }),
      { scroll: false }
    );

  const resultFilter = useResultFilter(state, go);
  const filters: Filter[] = [resultFilter];
  if (streams.length > 0) {
    filters.push({
      label: t("list.stream"),
      groups: [
        [
          {
            value: ALL,
            label: t("list.all"),
            icon: <EntityIcon kind="stream" className={ICON} />,
          },
          ...streams.map((stream) => ({
            value: stream.id,
            label: <span className="truncate">{stream.name}</span>,
            icon: <EntityIcon kind="stream" className={ICON} />,
          })),
        ],
      ],
      value: state.stream ?? ALL,
      onChange: (value) =>
        go({ stream: value === ALL ? undefined : value, source: undefined }),
    });
  }
  const sourceChoices = Object.entries(sources)
    .filter(([, source]) => source.streamId === state.stream)
    .sort((a, b) => a[1].name.localeCompare(b[1].name));
  if (sourceChoices.length > 1) {
    filters.push({
      label: t("list.provider"),
      groups: [
        [
          {
            value: ALL,
            label: t("list.all"),
            icon: <Shapes className={ICON} />,
          },
          ...sourceChoices.map(([id, source]) => ({
            value: id,
            label: <span className="truncate">{source.name}</span>,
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
      ],
      value: state.source ?? ALL,
      onChange: (value) => go({ source: value === ALL ? undefined : value }),
    });
  }

  return (
    // The subheader's own width decides whether the menu stands in for the rail (globals.css,
    // `feed-toolbar`), not the screen's: the sidebar takes its share.
    <div className="feed-toolbar-cq flex h-full w-full min-w-0 flex-1">
      <SubheaderToolbar
        search={
          <SearchInput
            urlParamName="kind"
            urlPath="/events"
            resetParamNames={["event", "before"]}
            placeholder={t("toolbar.kindPlaceholder")}
          />
        }
        controls={
          <>
            <div className="feed-filters-inline">
              <ToolbarSelect<string> {...resultFilter} />
            </div>
            <FiltersMenu filters={filters} />
          </>
        }
      />
    </div>
  );
}
