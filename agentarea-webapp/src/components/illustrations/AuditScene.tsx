"use client";

import { Bot, KeyRound, UserRound, type LucideIcon } from "lucide-react";
import {
  Appear,
  Bar,
  Card,
  Glyph,
  Lifted,
  Parcel,
  Route,
  Scene,
  Tile,
} from "./kit";

const D = 7;

/** Who acted, and the log row their action leaves. */
const ACTORS: {
  y: number;
  icon: LucideIcon;
  className: string;
  row: number;
  from: number;
  w: number;
}[] = [
  {
    y: 60,
    icon: UserRound,
    className: "text-link",
    row: 82,
    from: 0.04,
    w: 92,
  },
  {
    y: 110,
    icon: Bot,
    className: "text-link",
    row: 116,
    from: 0.22,
    w: 76,
  },
  {
    y: 160,
    icon: KeyRound,
    className: "text-status-attention",
    row: 150,
    from: 0.4,
    w: 84,
  },
];

/** A person, an agent and an API key each act; every action lands in the log with who and when. */
export default function AuditScene() {
  return (
    <Scene>
      {ACTORS.map(({ y, icon, className, row, from }) => (
        <g key={y}>
          <Route
            d={`M142 ${y} C 200 ${y}, 220 ${row}, 266 ${row}`}
            end={[266, row]}
            dur={D}
            from={from}
            to={from + 0.14}
          >
            <Parcel />
          </Route>
          <Tile x={120} y={y} size={40} icon={icon} iconClassName={className} />
        </g>
      ))}

      <Lifted>
        <Card x={266} y={36} w={270} h={148} />
      </Lifted>
      <Bar x={282} y={49} w={56} h={6} tone="strong" />
      <line x1="266" y1="66" x2="536" y2="66" className="stroke-border" />
      {ACTORS.map(({ icon, className, row, from, w }) => (
        <Appear key={row} at={from + 0.15} dur={D}>
          <Bar x={282} y={row - 2} w={34} h={4} tone="faint" />
          <circle cx="336" cy={row} r="9" className="fill-muted" />
          <Glyph icon={icon} x={336} y={row} size={10} className={className} />
          <Bar x={352} y={row - 3} w={w} h={6} tone="strong" />
          <rect
            x="470"
            y={row - 7}
            width="50"
            height="14"
            rx="7"
            className="fill-muted"
          />
          <Bar x={480} y={row - 1.5} w={30} h={3} />
        </Appear>
      ))}
    </Scene>
  );
}
