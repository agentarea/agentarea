"use client";

import { Boxes, FileText } from "lucide-react";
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
  useScene,
} from "./kit";

const D = 7;
/** When the sandbox stops; what it published stays. */
const STOP = 0.66;

const WORK = [92, 112, 132, 152] as const;
const PUBLISHED = [
  { y: 90, w: 86, at: 0.24 },
  { y: 124, w: 70, at: 0.44 },
] as const;

/** A task works in its sandbox and publishes files out of it; the sandbox goes, the published files stay. */
export default function ArtifactsScene() {
  const { moving } = useScene();
  return (
    <Scene>
      {/* The sandbox: working files while the task runs, then gone. */}
      <g opacity={moving ? 1 : 0.4}>
        <Loop
          attr="opacity"
          values={[1, 1, 0.35, 0.35, 1]}
          times={[0, STOP, STOP + 0.06, 0.96, 1]}
          dur={D}
        />
        <Lifted>
          <Card x={44} y={54} w={176} h={118} rx={14} />
        </Lifted>
        <Tile
          x={72}
          y={76}
          size={28}
          icon={Boxes}
          iconClassName="text-sky-500"
        />
        <Bar x={94} y={73} w={60} h={6} tone="strong" />
        {WORK.map((y, i) => (
          <g key={y}>
            <Glyph icon={FileText} x={68} y={y + 12} size={10} />
            <Bar x={80} y={y + 10} w={[96, 70, 110, 60][i]} h={4} />
          </g>
        ))}
      </g>

      {PUBLISHED.map(({ y, at }) => (
        <Route
          key={y}
          d={`M220 112 C 270 112, 280 ${y}, 318 ${y}`}
          end={[318, y]}
          dur={D}
          from={at - 0.16}
          to={at}
        >
          <Parcel icon={FileText} />
        </Route>
      ))}

      <Lifted>
        <Card x={318} y={46} w={222} h={128} />
      </Lifted>
      <Bar x={334} y={59} w={64} h={6} tone="strong" />
      <line x1="318" y1="74" x2="540" y2="74" className="stroke-border" />
      <line x1="318" y1="107" x2="540" y2="107" className="stroke-border" />
      {PUBLISHED.map(({ y, w, at }) => (
        <Appear key={y} at={at} dur={D}>
          <circle
            cx="340"
            cy={y}
            r="10"
            className="fill-primary"
            opacity="0.14"
          />
          <Glyph
            icon={FileText}
            x={340}
            y={y}
            size={11}
            className="text-primary"
          />
          <Bar x={358} y={y - 6} w={w} tone="strong" />
          <Bar x={358} y={y + 3} w={40} />
        </Appear>
      ))}
    </Scene>
  );
}
