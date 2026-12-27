"use client";

import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { Paperclip } from "lucide-react";
import type { FeedEventResponse } from "@/api/client/types.gen";
import { AgentAvatar, type AgentAvatarAgent } from "@/components/AgentAvatar";
import EventTime from "@/components/EventTime";
import SourceMark from "@/components/SourceMark";
import SourceTypeMark from "@/components/SourceTypeMark";
import { InteractiveListRow } from "@/components/ui/interactive-list-row";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { eventFate, platformOutcome } from "@/lib/eventFeed";
import {
  isPlatformEvent,
  plainSummary,
  storyChains,
  storyFate,
  type FeedStory,
  type StoryFate,
} from "@/lib/feedStories";
import type { SourceDisplay } from "@/lib/sourceDisplay";
import { sourceTypeBySlug, type SourceType } from "@/lib/sourceTypes";
import type { StatusKind } from "@/lib/status";
import { cn } from "@/lib/utils";

export type FeedAgent = AgentAvatarAgent & { name: string };

/** What the rows name their events by. */
export interface FeedNames {
  sourceTypes: SourceType[];
  /** Each own source by id, as `sourceDisplay` names and draws it. */
  sources: Record<string, SourceDisplay>;
  agents: Map<string, FeedAgent>;
  streams: Map<string, string>;
}

const FATE_KIND: Record<
  Exclude<StoryFate["key"], "tasks" | "nobody" | "outcome" | "mixed">,
  StatusKind
> = {
  queued: "queued",
  processing: "running",
  skipped: "off",
  passedOn: "done",
  failed: "failed",
};

/**
 * An event in words: what it was, the rest of it, and the mark it is drawn by.
 * `untitled`, under a row that already says what it was, it is named by where
 * it came from.
 */
function useEventText(
  event: FeedEventResponse,
  names: FeedNames,
  untitled = false
) {
  const t = useTranslations("EventsPage.row");
  if (isPlatformEvent(event)) {
    // An agent no longer listed (removed, or a harness's own) keeps the same
    // row under a neutral name.
    const agent = event.sender ? names.agents.get(event.sender) : undefined;
    const name = agent?.name ?? t("agent");
    return {
      glyph: (
        <AgentAvatar
          agent={agent ?? { id: event.sender ?? event.event_id, name }}
          size="xs"
        />
      ),
      what: name,
      detail: event.summary ? plainSummary(event.summary) : null,
    };
  }
  const type = sourceTypeBySlug(names.sourceTypes, event.source_type);
  const source = event.source_id ? names.sources[event.source_id] : undefined;
  const from =
    source?.name ??
    type?.name ??
    event.source_type ??
    names.streams.get(event.stream_id);
  // A kind the source type only ever emits ("item" of a feed) says nothing.
  const onlyKind = type?.events.length === 1 && type.events[0] === event.kind;
  const what =
    (untitled && from) ||
    (event.summary && plainSummary(event.summary)) ||
    (onlyKind ? (from ?? event.kind) : event.kind);
  const detail = [from, onlyKind ? null : event.kind, event.sender]
    .filter((part) => part && part.toLowerCase() !== what.toLowerCase())
    .join(" · ");
  return {
    glyph: source ? (
      <SourceMark
        identity={source.identity}
        hueKey={source.name}
        inline
        className="h-3.5 w-3.5"
      />
    ) : (
      <SourceTypeMark
        type={type}
        slug={event.source_type}
        inline
        className="h-3.5 w-3.5"
      />
    ),
    what,
    detail,
  };
}

function Fate({ fate }: { fate: StoryFate }) {
  const t = useTranslations("EventsPage.row");
  // An event nobody takes is only recorded: nothing to say.
  if (fate.key === "nobody") return null;
  let kind: StatusKind;
  let label: string;
  switch (fate.key) {
    case "outcome":
      kind = fate.outcome.status;
      label = t(`task.${fate.outcome.key}`);
      break;
    case "mixed":
      kind = fate.status;
      label = fate.counts
        .map(({ status, count }) => t(`ended.${status}`, { count }))
        .join(", ");
      break;
    case "tasks":
      kind = fate.status;
      label = t("fate.tasks", {
        count: fate.count,
        status: t(`taskStatus.${fate.status}`),
      });
      break;
    case "failed":
      kind = "failed";
      label = t("fate.failed", { count: fate.count });
      break;
    default:
      kind = FATE_KIND[fate.key];
      label = t(`fate.${fate.key}`);
  }
  return (
    <StatusIndicator size="sm" kind={kind} title={label}>
      {/* A phone has room for the title or the words of its status, not both. */}
      <span className="sr-only md:not-sr-only">{label}</span>
    </StatusIndicator>
  );
}

/** A row's mark; the marks of an unfolded story are strung on one line. */
function Glyph({
  up = false,
  down = false,
  children,
}: {
  up?: boolean;
  down?: boolean;
  children: ReactNode;
}) {
  return (
    <span
      className={cn(
        "relative grid h-5 w-5 shrink-0 place-items-center",
        up &&
          "before:absolute before:bottom-full before:left-1/2 before:mb-0.5 before:h-8 before:w-px before:bg-border",
        down &&
          "after:absolute after:left-1/2 after:top-full after:mt-0.5 after:h-8 after:w-px after:bg-border"
      )}
    >
      {children}
    </span>
  );
}

function Time({ value }: { value: string }) {
  return (
    <span className="w-10 whitespace-nowrap md:w-16 font-mono text-caption tabular-nums text-muted-foreground">
      <EventTime value={value} style="time" />
    </span>
  );
}

function Attachments({ event }: { event: FeedEventResponse }) {
  const t = useTranslations("EventsPage.row");
  if (event.attachments === 0) return null;
  return (
    <Paperclip
      aria-label={t("attachments")}
      className="h-3 w-3 shrink-0 text-muted-foreground"
    />
  );
}

function Result({ children }: { children: ReactNode }) {
  return (
    <span className="flex min-w-0 max-w-[45%] shrink-0 justify-end text-caption empty:hidden md:max-w-[240px]">
      {children}
    </span>
  );
}

/**
 * One story of the feed: when it last moved, what it is about, what came of it
 * under that, and how it stands. One of several events unfolds into them.
 */
export function StoryRow({
  story,
  names,
  expanded,
  selected,
  onClick,
}: {
  story: FeedStory;
  names: FeedNames;
  /** Its events show below; undefined for a story of one event. */
  expanded: boolean | undefined;
  selected: boolean;
  onClick: () => void;
}) {
  const t = useTranslations("EventsPage.row");
  const { events, subject, reply } = story;
  const text = useEventText(subject, names);
  const answer = reply?.summary ? plainSummary(reply.summary) : null;
  const answeredBy =
    (reply?.sender && names.agents.get(reply.sender)?.name) || t("agent");
  // A cancelled task says nothing of what the others did.
  const told = isPlatformEvent(subject)
    ? events.findLast((e) => e.summary && e.kind !== "task.cancelled")
    : undefined;
  const detail = answer
    ? `${answeredBy}: ${answer}`
    : told?.summary
      ? plainSummary(told.summary)
      : text.detail;
  const tasks = isPlatformEvent(subject) ? storyChains(story) : 1;

  return (
    <InteractiveListRow
      onClick={onClick}
      selected={selected}
      pressed={expanded}
      showIndicator={false}
      className="gap-3 py-2 text-compact"
      dividerClassName={expanded ? "" : undefined}
      start={<Time value={events[events.length - 1].received_at} />}
    >
      <div className="flex min-w-0 flex-1 items-center gap-3">
        <Glyph down={expanded}>{text.glyph}</Glyph>
        <span className="min-w-0 flex-1">
          <span className="flex min-w-0 items-center gap-2">
            <span className="min-w-0 truncate font-medium">{text.what}</span>
            {events.length > 1 && (
              <span className="shrink-0 rounded-full bg-muted px-[7px] text-caption tabular-nums text-muted-foreground">
                {tasks > 1
                  ? t("tasks", { count: tasks })
                  : t("events", { count: events.length })}
              </span>
            )}
            <Attachments event={subject} />
          </span>
          {detail && (
            <span className="block truncate text-muted-foreground">
              {detail}
            </span>
          )}
        </span>
        <Result>
          <Fate fate={storyFate(story)} />
        </Result>
      </div>
    </InteractiveListRow>
  );
}

/** One event of an unfolded story, a row like any other under its own. */
export function EventRow({
  event,
  names,
  untitled,
  last,
  selected,
  onOpen,
}: {
  event: FeedEventResponse;
  names: FeedNames;
  /** The story's own row already says what it was. */
  untitled: boolean;
  last: boolean;
  selected: boolean;
  onOpen: () => void;
}) {
  const text = useEventText(event, names, untitled);
  const outcome = isPlatformEvent(event) ? platformOutcome(event.kind) : null;
  return (
    <InteractiveListRow
      onClick={onOpen}
      selected={selected}
      showIndicator={false}
      className="gap-3 py-2 text-compact"
      dividerClassName=""
      start={<Time value={event.received_at} />}
    >
      <div className="flex min-w-0 flex-1 items-center gap-3">
        <Glyph up down={!last}>
          {text.glyph}
        </Glyph>
        <span className="min-w-0 flex-1">
          <span className="flex min-w-0 items-center gap-2">
            <span className="min-w-0 truncate">{text.what}</span>
            <Attachments event={event} />
          </span>
          {text.detail && (
            <span className="block truncate text-muted-foreground">
              {text.detail}
            </span>
          )}
        </span>
        <Result>
          <Fate
            fate={
              outcome
                ? { key: "outcome", outcome }
                : eventFate(event.processing)
            }
          />
        </Result>
      </div>
    </InteractiveListRow>
  );
}
