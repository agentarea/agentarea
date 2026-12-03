"use client";

import { Globe, KeyRound, Lock, Server, Sparkles } from "lucide-react";
import {
  Appear,
  Bar,
  Card,
  Done,
  Glyph,
  Lifted,
  Parcel,
  Route,
  Scene,
  Tile,
} from "./kit";

const D = 6;
const DOTS = 8;

const USERS = [
  { y: 50, icon: Sparkles, className: "text-violet-500", w: 70 },
  { y: 110, icon: Server, className: "text-emerald-600", w: 84 },
  { y: 170, icon: Globe, className: "text-sky-500", w: 62 },
] as const;

/** One key, stored once and masked, reaches every provider and connection that uses it. */
export default function SecretsScene() {
  return (
    <Scene>
      <Lifted>
        <Card x={56} y={66} w={196} h={88} rx={14} />
      </Lifted>
      <Tile
        x={88}
        y={94}
        size={34}
        icon={KeyRound}
        iconClassName="text-primary"
      />
      <Bar x={114} y={88} w={86} h={6} tone="strong" />
      <Bar x={114} y={99} w={54} />
      <rect
        x="72"
        y="116"
        width="164"
        height="24"
        rx="7"
        className="fill-muted"
        opacity="0.7"
      />
      {Array.from({ length: DOTS }, (_, i) => (
        <Appear key={i} at={0.02 + i * 0.015} dur={D}>
          <circle
            cx={86 + i * 11}
            cy="128"
            r="3"
            className="fill-foreground"
            opacity="0.6"
          />
        </Appear>
      ))}
      <Glyph icon={Lock} x={222} y={128} size={11} />

      {USERS.map(({ y, icon, className, w }, i) => {
        const from = 0.2 + i * 0.07;
        const to = from + 0.16;
        return (
          <g key={y}>
            <Route
              d={`M252 110 C 320 110, 326 ${y}, 388 ${y}`}
              end={[388, y]}
              dur={D}
              from={from}
              to={to}
            >
              <Parcel icon={KeyRound} />
            </Route>
            <Lifted>
              <Card x={388} y={y - 21} w={150} h={42} rx={11} />
            </Lifted>
            <circle
              cx="410"
              cy={y}
              r="11"
              className="fill-muted"
              opacity="0.9"
            />
            <Glyph icon={icon} x={410} y={y} size={12} className={className} />
            <Bar x={428} y={y - 6} w={w} tone="strong" />
            <Bar x={428} y={y + 3} w={46} />
            <Done x={520} y={y} r={6} dur={D} at={to + 0.02} />
          </g>
        );
      })}
    </Scene>
  );
}
