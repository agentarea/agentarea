"use client";

import { CalendarClock, Clock, Zap, type LucideIcon } from "lucide-react";
import { Bar, Card, Done, Lifted, Loop, Scene, Tile, useScene } from "./kit";

const D = 8;
const START = 60;
const END = 520;
const TRACK = 168;

/** What waits on the timeline: where it sits, and the moment "now" reaches it. */
const EVENTS: {
  x: number;
  icon: LucideIcon;
  className: string;
  w: number;
}[] = [
  { x: 150, icon: Zap, className: "text-amber-500", w: 54 },
  { x: 290, icon: CalendarClock, className: "text-primary", w: 66 },
  { x: 430, icon: Clock, className: "text-violet-500", w: 48 },
];

const at = (x: number) => (x - START) / (END - START);

/** Schedules and booked tasks wait on a timeline; each runs as "now" reaches it. */
export default function UpcomingScene() {
  const { moving } = useScene();
  const still = 220;
  return (
    <Scene>
      <line
        x1={START}
        y1={TRACK}
        x2={END}
        y2={TRACK}
        className="stroke-border"
        strokeWidth="2"
        strokeLinecap="round"
      />
      {Array.from({ length: 12 }, (_, i) => {
        const x = START + 20 + i * 38;
        return (
          <line
            key={x}
            x1={x}
            y1={TRACK - 3}
            x2={x}
            y2={TRACK + 3}
            className="stroke-border"
          />
        );
      })}

      {EVENTS.map(({ x, icon, className, w }) => (
        <g key={x}>
          <line
            x1={x}
            y1={132}
            x2={x}
            y2={TRACK}
            className="stroke-border"
            strokeDasharray="3 3"
          />
          <circle
            cx={x}
            cy={TRACK}
            r="4"
            className="fill-muted-foreground"
            opacity="0.4"
          />
          <Lifted>
            <Card x={x - 54} y={52} w={108} h={80} rx={12} />
          </Lifted>
          <Tile x={x} y={80} size={34} icon={icon} iconClassName={className} />
          <Bar x={x - w / 2} y={106} w={w} tone="strong" />
          <Bar x={x - 20} y={117} w={40} />
          <Done x={x + 20} y={64} r={6} dur={D} at={at(x) + 0.02} />
        </g>
      ))}

      {/* "Now" travels the timeline once per loop. */}
      <g>
        <line
          x1={moving ? START : still}
          y1={TRACK - 14}
          x2={moving ? START : still}
          y2={TRACK + 14}
          className="stroke-primary"
          strokeWidth="2"
          strokeLinecap="round"
        >
          <Loop attr="x1" values={[START, END]} times={[0, 1]} dur={D} />
          <Loop attr="x2" values={[START, END]} times={[0, 1]} dur={D} />
        </line>
        <circle
          cx={moving ? START : still}
          cy={TRACK}
          r="5"
          className="fill-primary"
        >
          <Loop attr="cx" values={[START, END]} times={[0, 1]} dur={D} />
        </circle>
      </g>
    </Scene>
  );
}
