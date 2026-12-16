"use client";

import { Bot, FileText, FolderOpen } from "lucide-react";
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

const FILES = [
  { y: 96, w: 92, at: 0.22 },
  { y: 124, w: 70, at: 0.36 },
  { y: 152, w: 84, at: 0.5 },
] as const;

/** An agent writes files, and the empty folder fills one by one. */
export default function FolderScene() {
  return (
    <Scene>
      <Tile x={130} y={118} size={52} icon={Bot} iconClassName="text-link" />
      {FILES.map(({ y, at }) => (
        <Route
          key={y}
          d={`M156 118 C 210 118, 230 ${y}, 278 ${y}`}
          end={[278, y]}
          dur={D}
          from={at - 0.14}
          to={at}
          ring={false}
          faint
        >
          <Parcel icon={FileText} />
        </Route>
      ))}

      <Lifted>
        <Card x={278} y={46} w={236} h={136} />
      </Lifted>
      <Glyph
        icon={FolderOpen}
        x={298}
        y={64}
        size={12}
        className="text-status-attention"
      />
      <Bar x={312} y={61} w={60} h={6} tone="strong" />
      <line x1="278" y1="78" x2="514" y2="78" className="stroke-border" />
      {FILES.map(({ y, w, at }) => (
        <Appear key={y} at={at} dur={D}>
          <Glyph icon={FileText} x={298} y={y} size={11} />
          <Bar x={312} y={y - 2.5} w={w} h={5} tone="strong" />
          <Bar x={462} y={y - 2} w={34} h={4} tone="faint" />
        </Appear>
      ))}
    </Scene>
  );
}
