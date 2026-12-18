"use client";

import { Server, Wrench } from "lucide-react";
import {
  Appear,
  Bar,
  Card,
  Glyph,
  Lifted,
  Parcel,
  Route,
  Scene,
  Spinner,
  Tile,
} from "./kit";

const D = 7;

/** Each tool the connection reports, and the policy pill it gets. */
const TOOLS = [
  { y: 84, w: 82, pill: "fill-status-success", at: 0.24 },
  { y: 112, w: 64, pill: "fill-status-success", at: 0.32 },
  { y: 140, w: 90, pill: "fill-status-attention", at: 0.4 },
  { y: 168, w: 70, pill: "fill-status-success", at: 0.48 },
] as const;

/** A connection is asked what it can do, and its tools fill the list one by one. */
export default function ToolsScene() {
  return (
    <Scene>
      <Tile
        x={128}
        y={110}
        size={56}
        icon={Server}
        iconClassName="text-status-success"
      />
      <Appear at={0} until={0.5} dur={D}>
        <circle cx="152" cy="86" r="9" className="fill-background" />
        <Spinner x={152} y={86} r={6} />
      </Appear>

      {TOOLS.map(({ y, at }) => (
        <Route
          key={y}
          d={`M156 110 C 210 110, 230 ${y}, 270 ${y}`}
          end={[270, y]}
          dur={D}
          from={at - 0.14}
          to={at}
          ring={false}
          faint
        >
          <Parcel icon={Wrench} />
        </Route>
      ))}

      <Lifted>
        <Card x={270} y={36} w={260} h={154} />
      </Lifted>
      <Bar x={286} y={50} w={58} h={6} tone="strong" />
      <line x1="270" y1="66" x2="530" y2="66" className="stroke-border" />
      {TOOLS.map(({ y, w, pill, at }) => (
        <Appear key={y} at={at} dur={D}>
          <circle cx="292" cy={y} r="9" className="fill-muted" />
          <Glyph icon={Wrench} x={292} y={y} size={10} />
          <Bar x={310} y={y - 2.5} w={w} h={5} tone="strong" />
          <rect
            x="474"
            y={y - 6}
            width="42"
            height="12"
            rx="6"
            className={pill}
            opacity="0.16"
          />
          <rect
            x="484"
            y={y - 1.25}
            width="22"
            height="2.5"
            rx="1.25"
            className={pill}
          />
        </Appear>
      ))}
    </Scene>
  );
}
