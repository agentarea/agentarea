"use client";

import { Bot } from "lucide-react";
import {
  Appear,
  Bar,
  Card,
  Lifted,
  Parcel,
  Route,
  Scene,
  Spinner,
  Tile,
} from "./kit";

const D = 7;

/** Each step the task takes, logged as it happens: when, what kind, how it went. */
const EVENTS = [
  { y: 82, dot: "fill-sky-500", w: 96 },
  { y: 106, dot: "fill-violet-500", w: 72 },
  { y: 130, dot: "fill-sky-500", w: 110 },
  { y: 154, dot: "fill-emerald-500", w: 84 },
] as const;

/** A running task leaves a trail of events, one row per step. */
export default function TaskEventsScene() {
  return (
    <Scene>
      <Tile x={96} y={110} size={52} icon={Bot} iconClassName="text-primary" />
      <Spinner x={118} y={88} r={6} />

      {EVENTS.map(({ y }, i) => (
        <Route
          key={y}
          d={`M122 110 C 180 110, 200 ${y}, 252 ${y}`}
          end={[252, y]}
          dur={D}
          from={0.04 + i * 0.14}
          to={0.16 + i * 0.14}
          ring={false}
          faint
        >
          <Parcel />
        </Route>
      ))}

      <Lifted>
        <Card x={252} y={44} w={288} h={136} />
      </Lifted>
      <Bar x={268} y={57} w={60} h={6} tone="strong" />
      <line x1="252" y1="70" x2="540" y2="70" className="stroke-border" />
      {EVENTS.map(({ y, dot, w }, i) => (
        <Appear key={y} at={0.17 + i * 0.14} dur={D}>
          <Bar x={268} y={y - 2} w={10} h={4} tone="faint" />
          <Bar x={288} y={y - 2} w={34} h={4} tone="soft" />
          <circle cx="340" cy={y} r="3.5" className={dot} />
          <Bar x={352} y={y - 2.5} w={w} h={5} tone="strong" />
        </Appear>
      ))}
    </Scene>
  );
}
