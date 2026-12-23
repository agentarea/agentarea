"use client";

import { FileText, FolderTree, Play } from "lucide-react";
import {
  Appear,
  Bar,
  Card,
  Glyph,
  Lifted,
  Loop,
  Parcel,
  Route,
  Scene,
  Tile,
} from "./kit";

const D = 6;

const FILES = [
  { y: 112, w: 64 },
  { y: 134, w: 52 },
  { y: 156, w: 70 },
] as const;

/** Rows of the saved list; `at` is when the deploy lands each one. */
const ROWS = [
  { y: 90, w: 96, at: 0.22 },
  { y: 124, w: 78, at: 0.3 },
  { y: 158, w: 88, at: 0.38 },
] as const;

/** A deployed tasks/ folder fills the saved list; one task is ready to run again. */
export default function SavedTasksScene() {
  return (
    <Scene>
      <Lifted>
        <Card x={48} y={56} w={170} h={118} rx={14} />
      </Lifted>
      <Tile
        x={76}
        y={82}
        size={30}
        icon={FolderTree}
        iconClassName="text-status-attention"
      />
      <Bar x={98} y={79} w={52} h={6} tone="strong" />
      {FILES.map(({ y, w }) => (
        <g key={y}>
          <Glyph icon={FileText} x={86} y={y} size={11} />
          <Bar x={98} y={y - 2} w={w} h={4} />
        </g>
      ))}

      <Route
        d="M218 115 C 250 115, 262 115, 290 115"
        end={[290, 115]}
        dur={D}
        from={0.04}
        to={0.2}
      >
        <Parcel icon={FileText} />
      </Route>

      <Lifted>
        <Card x={290} y={36} w={244} h={148} />
      </Lifted>
      <Bar x={306} y={49} w={70} h={6} tone="strong" />
      <line x1="290" y1="66" x2="534" y2="66" className="stroke-border" />
      {[107, 141].map((y) => (
        <line
          key={y}
          x1="290"
          y1={y}
          x2="534"
          y2={y}
          className="stroke-border"
        />
      ))}
      {ROWS.map(({ y, w, at }, i) => (
        <Appear key={y} at={at} dur={D}>
          <circle cx="312" cy={y} r="10" className="fill-muted" />
          <Glyph icon={FileText} x={312} y={y} size={11} />
          <Bar x={330} y={y - 6} w={w} tone="strong" />
          <Bar x={330} y={y + 3} w={56} />
          <circle
            cx="510"
            cy={y}
            r="9"
            className={i === 0 ? "fill-primary" : "fill-muted"}
          >
            {i === 0 && (
              <Loop
                attr="r"
                values={[9, 9, 11, 9, 9]}
                times={[0, 0.56, 0.6, 0.64, 1]}
                dur={D}
              />
            )}
          </circle>
          <Glyph
            icon={Play}
            x={511}
            y={y}
            size={9}
            className={i === 0 ? "text-primary-foreground" : "text-muted-foreground"}
            strokeWidth={2.5}
          />
        </Appear>
      ))}
    </Scene>
  );
}
