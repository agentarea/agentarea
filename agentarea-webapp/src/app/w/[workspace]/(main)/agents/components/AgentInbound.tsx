"use client";

import { createElement, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import { UserRound, type LucideIcon } from "lucide-react";
import { LANE_ICON } from "@/app/w/[workspace]/(main)/triggers/components/triggerDisplay";
import { useScheduleText } from "@/app/w/[workspace]/(main)/triggers/components/useScheduleText";
import EntityMark from "@/components/EntityMark";
import { Hint } from "@/components/ui/hint";
import { ENTITY_ICONS } from "@/lib/entity-icons";
import {
  channelKinds,
  type AgentInbound as Inbound,
  type InboundItem,
} from "./inbound";

/** Channel logos shown in the cell before the rest fold into "+N". */
const MAX_CHANNEL_MARKS = 3;

/** A channel or event source's logo, its lane's glyph when it has none. */
function SourceLogo({
  item,
  fallback,
  className,
  glyphClassName,
}: {
  item: InboundItem;
  fallback: LucideIcon;
  className: string;
  glyphClassName: string;
}) {
  if (!item.identity) {
    return createElement(fallback, {
      "aria-hidden": true,
      className: `${className} ${glyphClassName}`,
    });
  }
  return (
    <EntityMark
      identity={item.identity}
      className={`${className} rounded-sm`}
      glyphClassName={glyphClassName}
    />
  );
}

function Glyph({ icon, count }: { icon: LucideIcon; count: number }) {
  return (
    <span className="inline-flex items-center gap-1">
      {createElement(icon, {
        "aria-hidden": true,
        className: "h-3.5 w-3.5 shrink-0",
      })}
      <span className="tabular-nums">{count}</span>
    </span>
  );
}

function Section({
  title,
  count,
  children,
}: {
  title: string;
  count: number;
  children: ReactNode;
}) {
  return (
    <span className="flex flex-col gap-1.5">
      <span className="text-meta font-medium uppercase tracking-wide text-background/50">
        {title} · {count}
      </span>
      {children}
    </span>
  );
}

function Row({
  mark,
  name,
  detail,
}: {
  mark: ReactNode;
  name: string;
  detail?: string | null;
}) {
  return (
    <span className="flex items-center gap-2 whitespace-nowrap">
      {mark}
      <span>{name}</span>
      {detail && <span className="text-background/50">{detail}</span>}
    </span>
  );
}

const HINT_MARK = "h-4 w-4 shrink-0";
const HINT_GLYPH = "text-background/60";

/**
 * Where the agent takes tasks from. Chats show as their services' logos, the
 * rest as a glyph and a count; the hover lists every way by group, schedules
 * with when they fire.
 */
export function AgentInbound({ inbound }: { inbound: Inbound | undefined }) {
  const t = useTranslations("AgentsPage");
  const scheduleText = useScheduleText();
  const channel = inbound?.channel ?? [];
  const event = inbound?.event ?? [];
  const schedule = inbound?.schedule ?? [];
  const delegators = inbound?.delegators ?? [];

  if (
    channel.length + event.length + schedule.length + delegators.length ===
    0
  ) {
    return (
      <Hint label={t("manualOnly")}>
        <span
          aria-label={t("manualOnly")}
          className="inline-flex text-muted-foreground/70"
        >
          <UserRound aria-hidden className="h-3.5 w-3.5" />
        </span>
      </Hint>
    );
  }

  const kinds = channelKinds(channel);
  const shownKinds = kinds.slice(0, MAX_CHANNEL_MARKS);
  const moreKinds = kinds.length - shownKinds.length;

  const hint = (
    <span className="flex min-w-[180px] flex-col gap-3 py-1">
      {channel.length > 0 && (
        <Section title={t("inboundLane.channel")} count={channel.length}>
          {channel.map((item, i) => (
            <Row
              key={i}
              name={item.name}
              detail={item.via}
              mark={
                <SourceLogo
                  item={item}
                  fallback={LANE_ICON.channel}
                  className={HINT_MARK}
                  glyphClassName={HINT_GLYPH}
                />
              }
            />
          ))}
        </Section>
      )}
      {event.length > 0 && (
        <Section title={t("inboundLane.event")} count={event.length}>
          {event.map((item, i) => (
            <Row
              key={i}
              name={item.name}
              detail={item.via}
              mark={
                <SourceLogo
                  item={item}
                  fallback={LANE_ICON.event}
                  className={HINT_MARK}
                  glyphClassName={HINT_GLYPH}
                />
              }
            />
          ))}
        </Section>
      )}
      {schedule.length > 0 && (
        <Section title={t("inboundLane.schedule")} count={schedule.length}>
          {schedule.map((item, i) => (
            <Row
              key={i}
              name={item.name}
              detail={item.cron ? scheduleText(item.cron) : null}
              mark={createElement(LANE_ICON.schedule, {
                "aria-hidden": true,
                className: `${HINT_MARK} ${HINT_GLYPH}`,
              })}
            />
          ))}
        </Section>
      )}
      {delegators.length > 0 && (
        <Section title={t("inboundLane.delegators")} count={delegators.length}>
          {delegators.map((name, i) => (
            <Row
              key={i}
              name={name}
              mark={createElement(ENTITY_ICONS.agent, {
                "aria-hidden": true,
                className: `${HINT_MARK} ${HINT_GLYPH}`,
              })}
            />
          ))}
        </Section>
      )}
    </span>
  );

  const summary = [
    [t("inboundLane.channel"), channel.length],
    [t("inboundLane.event"), event.length],
    [t("inboundLane.schedule"), schedule.length],
    [t("inboundLane.delegators"), delegators.length],
  ]
    .filter(([, n]) => Number(n) > 0)
    .map(([label, n]) => `${label}: ${n}`)
    .join(", ");

  return (
    <Hint label={hint}>
      <span
        aria-label={summary}
        className="inline-flex items-center gap-3 whitespace-nowrap text-caption text-muted-foreground"
      >
        {shownKinds.length > 0 && (
          <span className="inline-flex items-center gap-1">
            {shownKinds.map((item, i) => (
              <SourceLogo
                key={i}
                item={item}
                fallback={LANE_ICON.channel}
                className="h-4 w-4 shrink-0"
                glyphClassName="text-muted-foreground"
              />
            ))}
            {moreKinds > 0 && (
              <span className="tabular-nums">+{moreKinds}</span>
            )}
          </span>
        )}
        {event.length > 0 && (
          <Glyph icon={LANE_ICON.event} count={event.length} />
        )}
        {schedule.length > 0 && (
          <Glyph icon={LANE_ICON.schedule} count={schedule.length} />
        )}
        {delegators.length > 0 && (
          <Glyph icon={ENTITY_ICONS.agent} count={delegators.length} />
        )}
      </span>
    </Hint>
  );
}
