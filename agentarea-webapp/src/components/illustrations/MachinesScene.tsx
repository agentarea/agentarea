"use client";

import { Boxes, SquareTerminal } from "lucide-react";
import { Bar, Card, Glyph, Hub, Lifted, Parcel, Route, Scene } from "./kit";

const D = 4;

const MACHINES = [
  { y: 42, icon: SquareTerminal, begin: 0 },
  { y: 122, icon: Boxes, begin: D / 2 },
] as const;

/** Your own servers hold a line to AgentArea and take the work it sends. */
export default function MachinesScene() {
  return (
    <Scene>
      {MACHINES.map(({ y, begin }) => (
        <Route
          key={y}
          d={`M190 110 C 260 110, 280 ${y + 28}, 356 ${y + 28}`}
          end={[356, y + 28]}
          dur={D}
          begin={begin}
        >
          <Parcel />
        </Route>
      ))}
      <Hub x={160} y={110} />
      {MACHINES.map(({ y, icon }) => (
        <g key={y}>
          <Lifted>
            <Card x={358} y={y} w={142} h={56} rx={10} />
          </Lifted>
          <Glyph icon={icon} x={380} y={y + 28} className="text-link" />
          <Bar x={400} y={y + 19} w={62} />
          <Bar x={400} y={y + 32} w={40} tone="soft" />
          <circle cx={482} cy={y + 28} r="4" className="fill-status-success" />
        </g>
      ))}
    </Scene>
  );
}
