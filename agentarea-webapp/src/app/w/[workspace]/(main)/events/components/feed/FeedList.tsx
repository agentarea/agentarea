"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useFormatter, useTranslations } from "next-intl";
import { ArrowUp } from "lucide-react";
import type { FeedEventResponse, Processing } from "@/api/client/types.gen";
import { Button } from "@/components/ui/button";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import {
  applyProcessing,
  applyRecorded,
  dayGroups,
  dayKey,
  matchesResult,
  neighbourEvent,
  type FeedState,
} from "@/lib/eventFeed";
import { feedStories, repeatsTitle, type FeedStory } from "@/lib/feedStories";
import type { SourceDisplay } from "@/lib/sourceDisplay";
import type { SourceType } from "@/lib/sourceTypes";
import { readOlderEventsAction } from "./actions";
import { DAY_CARD, DayDivider } from "./FeedDay";
import FeedEmptyState from "./FeedEmptyState";
import { useFeedLive } from "./FeedLive";
import { EventRow, StoryRow, type FeedAgent, type FeedNames } from "./FeedRow";
import { useFeedSelection } from "./FeedSelection";

/** Scrolled further than this, a new event waits behind the "N new" pill. */
const AT_TOP_PX = 48;

function scrollParent(node: HTMLElement | null): HTMLElement | null {
  let current = node?.parentElement ?? null;
  while (current) {
    const overflow = getComputedStyle(current).overflowY;
    if (overflow === "auto" || overflow === "scroll") return current;
    current = current.parentElement;
  }
  return null;
}

const rowId = (eventId: string) => `feed-row-${eventId}`;

function isTyping(target: EventTarget | null): boolean {
  return (
    target instanceof HTMLElement &&
    (target.isContentEditable ||
      ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName))
  );
}

/**
 * The workspace feed's rows: the page the server read, and what arrived since
 * on top, one table per day and one row per story. A story of several events
 * unfolds into them; an event opens in the side panel (`?event=`, set in
 * place); up and down move through the list.
 */
export default function FeedList({
  initial,
  nextBefore,
  state,
  streams,
  sourceTypes,
  sources,
  agents,
}: {
  initial: FeedEventResponse[];
  nextBefore: number | null;
  state: FeedState;
  streams: { id: string; name: string }[];
  sourceTypes: SourceType[];
  /** Each own source by id, as `sourceDisplay` names and draws it. */
  sources: Record<string, SourceDisplay>;
  agents: FeedAgent[];
}) {
  const t = useTranslations("EventsPage.list");
  const router = useWorkspaceRouter();
  const { listen } = useFeedLive();
  const { selected, select } = useFeedSelection();
  const listRef = useRef<HTMLDivElement>(null);
  const [arrived, setArrived] = useState<FeedEventResponse[]>([]);
  const [held, setHeld] = useState<FeedEventResponse[]>([]);
  const [moved, setMoved] = useState<Record<string, Processing>>({});
  const [older, setOlder] = useState<FeedEventResponse[]>([]);
  const [cursor, setCursor] = useState(nextBefore);
  const [loadingOlder, setLoadingOlder] = useState(false);
  const [olderFailed, setOlderFailed] = useState(false);
  const endRef = useRef<HTMLDivElement>(null);
  // The viewer's clock, known once mounted.
  const [now, setNow] = useState<number | null>(null);
  const format = useFormatter();
  const live = state.before === undefined;

  useEffect(() => {
    setNow(Date.now());
    const timer = setInterval(() => setNow(Date.now()), 60_000);
    return () => clearInterval(timer);
  }, []);

  useEffect(() => {
    if (!live) return;
    return listen((message) => {
      if (message.type === "resync") {
        router.refresh();
        return;
      }
      if (message.type === "recorded") {
        const parent = scrollParent(listRef.current);
        if (parent && parent.scrollTop > AT_TOP_PX) {
          setHeld((rows) => applyRecorded(rows, message.event));
        } else {
          setArrived((rows) => applyRecorded(rows, message.event));
        }
        return;
      }
      setMoved((all) => ({ ...all, [message.eventId]: message.processing }));
    });
  }, [listen, live, router]);

  const rows = useMemo(() => {
    const seen = new Set(initial.map((e) => e.event_id));
    let merged = [...initial, ...older.filter((e) => !seen.has(e.event_id))];
    for (const event of arrived) merged = applyRecorded(merged, event);
    for (const [id, processing] of Object.entries(moved)) {
      merged = applyProcessing(merged, id, processing);
    }
    return merged.filter((e) => matchesResult(e, state.result));
  }, [initial, older, arrived, moved, state.result]);

  const loadOlder = async () => {
    if (cursor == null || loadingOlder) return;
    setLoadingOlder(true);
    setOlderFailed(false);
    const page = await readOlderEventsAction(state, cursor).catch(() => null);
    setLoadingOlder(false);
    if (!page) {
      setOlderFailed(true);
      return;
    }
    setOlder((rows) => [...rows, ...page.events]);
    setCursor(page.nextBefore);
  };

  useEffect(() => {
    const end = endRef.current;
    if (!end || cursor == null || loadingOlder || olderFailed) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) void loadOlder();
      },
      { root: scrollParent(end), rootMargin: "400px" }
    );
    observer.observe(end);
    return () => observer.disconnect();
  });

  /** The stories the viewer unfolded, by any event they held then. */
  const [unfolded, setUnfolded] = useState<ReadonlySet<string>>(new Set());
  const groups = useMemo(() => {
    const stories = new Map(
      feedStories(rows, (event) => dayKey(event, format)).map((story) => [
        story.events[story.events.length - 1],
        story,
      ])
    );
    return dayGroups(
      [...stories.keys()],
      new Date(now ?? Date.now()),
      format
    ).map((group) => ({
      ...group,
      stories: group.events.flatMap((event) => stories.get(event) ?? []),
    }));
  }, [rows, now, format]);
  const isOpen = (story: FeedStory) =>
    story.events.length > 1 &&
    story.events.some(
      (e) => e.event_id === selected || unfolded.has(e.event_id)
    );
  const visible = groups.flatMap((group) =>
    group.stories.flatMap((story) =>
      isOpen(story) ? story.events.toReversed() : story.events.slice(0, 1)
    )
  );
  const toggle = (story: FeedStory) => {
    const ids = story.events.map((e) => e.event_id);
    if (!isOpen(story)) {
      setUnfolded((all) => new Set(all).add(ids[0]));
      return;
    }
    setUnfolded((all) => new Set([...all].filter((id) => !ids.includes(id))));
    if (selected && ids.includes(selected)) select(null);
  };

  const waiting = held.filter(
    (e) =>
      matchesResult(e, state.result) &&
      !rows.some((r) => r.event_id === e.event_id)
  );

  const showHeld = () => {
    setArrived((rows) => held.reduce(applyRecorded, rows));
    setHeld([]);
    scrollParent(listRef.current)?.scrollTo({ top: 0, behavior: "smooth" });
  };

  useEffect(() => {
    const parent = scrollParent(listRef.current);
    if (!parent || held.length === 0) return;
    const onScroll = () => {
      if (parent.scrollTop <= AT_TOP_PX) {
        setArrived((rows) => held.reduce(applyRecorded, rows));
        setHeld([]);
      }
    };
    parent.addEventListener("scroll", onScroll, { passive: true });
    return () => parent.removeEventListener("scroll", onScroll);
  }, [held]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (isTyping(e.target) || e.metaKey || e.ctrlKey || e.altKey) return;
      const step =
        e.key === "ArrowDown" || e.key === "j"
          ? 1
          : e.key === "ArrowUp" || e.key === "k"
            ? -1
            : 0;
      if (step === 0) return;
      const next = neighbourEvent(visible, selected ?? undefined, step);
      if (!next) return;
      e.preventDefault();
      select(next, selected != null);
      document
        .getElementById(rowId(next))
        ?.scrollIntoView({ block: "nearest" });
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [visible, selected, select]);

  const names: FeedNames = {
    sourceTypes,
    sources,
    agents: new Map(agents.map((a) => [a.id, a])),
    streams: new Map(streams.map((s) => [s.id, s.name])),
  };
  return (
    <div ref={listRef} className="min-w-0 space-y-4">
      {waiting.length > 0 && (
        <div className="sticky top-0 z-10 flex justify-center">
          <Button
            size="xs"
            variant="primaryOutline"
            className="gap-1 rounded-full px-3 shadow"
            onClick={showHeld}
          >
            <ArrowUp />
            {t("newEvents", { count: waiting.length })}
          </Button>
        </div>
      )}
      {rows.length === 0 ? (
        <FeedEmptyState state={state} />
      ) : (
        <div className="space-y-5">
          {groups.map((group) => (
            <section key={group.key} className="space-y-2">
              <DayDivider>
                {group.relative
                  ? t(group.relative)
                  : format.dateTime(group.date, {
                      day: "numeric",
                      month: "long",
                      year: "numeric",
                    })}
              </DayDivider>
              <div className={DAY_CARD}>
                {group.stories.map((story) => {
                  const single = story.events.length === 1;
                  const open = isOpen(story);
                  return (
                    <div
                      key={story.id}
                      id={single ? rowId(story.id) : undefined}
                    >
                      <StoryRow
                        story={story}
                        names={names}
                        expanded={single ? undefined : open}
                        selected={single && story.id === selected}
                        onClick={() =>
                          single ? select(story.id) : toggle(story)
                        }
                      />
                      {open && (
                        <div className="border-b border-border">
                          {story.events.toReversed().map((event, i, all) => (
                            <div
                              key={event.event_id}
                              id={rowId(event.event_id)}
                            >
                              <EventRow
                                event={event}
                                names={names}
                                untitled={repeatsTitle(story, event)}
                                last={i === all.length - 1}
                                selected={event.event_id === selected}
                                onOpen={() => select(event.event_id)}
                              />
                            </div>
                          ))}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            </section>
          ))}
        </div>
      )}
      <div ref={endRef}>
        {cursor != null && (
          <Button
            size="xs"
            variant="ghost"
            disabled={loadingOlder}
            onClick={() => void loadOlder()}
          >
            {loadingOlder ? t("loadingOlder") : t("older")}
          </Button>
        )}
      </div>
    </div>
  );
}
