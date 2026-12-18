"use client";

import { FolderGit2, Library, Package } from "lucide-react";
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

const D = 6;

/** Catalog cells: the platform's are there already, yours land as the sources sync. */
const CELLS = [
  { x: 316, y: 76 },
  { x: 426, y: 76, at: 0.28 },
  { x: 316, y: 138, at: 0.42 },
  { x: 426, y: 138, at: 0.5 },
] as const;

function Cell({ x, y, mine }: { x: number; y: number; mine?: boolean }) {
  return (
    <g>
      <rect
        x={x}
        y={y}
        width="98"
        height="50"
        rx="9"
        className={mine ? "fill-primary stroke-primary" : "fill-muted"}
        fillOpacity={mine ? 0.06 : 0.6}
        strokeOpacity={mine ? 0.35 : 0}
      />
      <Glyph
        icon={Package}
        x={x + 18}
        y={y + 17}
        size={12}
        className={mine ? "text-link" : undefined}
      />
      <Bar x={x + 30} y={y + 14} w={52} tone="strong" />
      <Bar x={x + 12} y={y + 32} w={70} tone="faint" />
    </g>
  );
}

/** A GitHub repo and an index URL feed the catalog, next to what the platform ships. */
export default function RegistriesScene() {
  return (
    <Scene>
      <Tile
        x={110}
        y={74}
        size={44}
        icon={FolderGit2}
        iconClassName="text-foreground"
      />
      <Tile
        x={110}
        y={150}
        size={44}
        icon={Library}
        iconClassName="text-status-attention"
      />
      <Route
        d="M132 74 C 200 74, 240 96, 300 100"
        end={[300, 100]}
        dur={D}
        from={0.1}
        to={0.26}
      >
        <Parcel icon={Package} />
      </Route>
      <Route
        d="M132 150 C 200 150, 240 140, 300 140"
        end={[300, 140]}
        dur={D}
        from={0.24}
        to={0.4}
      >
        <Parcel icon={Package} />
      </Route>

      <Lifted>
        <Card x={300} y={36} w={240} h={168} />
      </Lifted>
      <Bar x={316} y={52} w={60} h={6} tone="strong" />
      {CELLS.map((cell) =>
        "at" in cell ? (
          <Appear key={`${cell.x}-${cell.y}`} at={cell.at} dur={D}>
            <Cell x={cell.x} y={cell.y} mine />
          </Appear>
        ) : (
          <Cell key={`${cell.x}-${cell.y}`} x={cell.x} y={cell.y} />
        )
      )}
    </Scene>
  );
}
