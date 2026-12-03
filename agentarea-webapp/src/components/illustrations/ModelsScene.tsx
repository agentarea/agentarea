"use client";

import { Bot, Cpu, KeyRound, Sparkles } from "lucide-react";
import {
  Appear,
  Bar,
  Card,
  Done,
  Glyph,
  Lifted,
  Loop,
  Parcel,
  Route,
  Scene,
  Tile,
  useScene,
} from "./kit";

const D = 6;

/** Each model row; `on` is when its switch flips, absent for one left off. */
const MODELS = [
  { y: 90, w: 78, on: 0.2 },
  { y: 124, w: 64, on: 0.28 },
  { y: 158, w: 70 },
] as const;

function Toggle({ y, on }: { y: number; on?: number }) {
  const { moving } = useScene();
  const off = 396;
  const lit = 408;
  return (
    <g>
      <rect
        x="388"
        y={y - 7}
        width="28"
        height="14"
        rx="7"
        className="fill-muted"
      />
      {on !== undefined && (
        <Appear at={on} dur={D}>
          <rect
            x="388"
            y={y - 7}
            width="28"
            height="14"
            rx="7"
            className="fill-primary"
          />
        </Appear>
      )}
      <circle
        cx={on !== undefined && !moving ? lit : off}
        cy={y}
        r="5"
        className="fill-background stroke-border"
      >
        {on !== undefined && (
          <Loop
            attr="cx"
            values={[off, off, lit, lit, off]}
            times={[0, on, on + 0.04, 0.97, 1]}
            dur={D}
            spline
          />
        )}
      </circle>
    </g>
  );
}

/** A provider's key opens its models; the ones switched on reach the agent. */
export default function ModelsScene() {
  return (
    <Scene>
      <Lifted>
        <Card x={36} y={74} w={150} h={72} rx={14} />
      </Lifted>
      <Tile
        x={64}
        y={98}
        size={30}
        icon={Sparkles}
        iconClassName="text-violet-500"
      />
      <Bar x={86} y={92} w={72} h={6} tone="strong" />
      {Array.from({ length: 7 }, (_, i) => (
        <circle
          key={i}
          cx={54 + i * 9}
          cy="128"
          r="2.6"
          className="fill-foreground"
          opacity="0.55"
        />
      ))}
      <Glyph icon={KeyRound} x={168} y={128} size={11} />

      <Route
        d="M186 110 C 206 110, 216 110, 236 110"
        end={[236, 110]}
        dur={D}
        from={0.04}
        to={0.16}
      >
        <Parcel icon={KeyRound} />
      </Route>

      <Lifted>
        <Card x={236} y={36} w={190} h={148} />
      </Lifted>
      <Bar x={252} y={49} w={60} h={6} tone="strong" />
      <line x1="236" y1="66" x2="426" y2="66" className="stroke-border" />
      {MODELS.map(({ y, w, ...rest }) => (
        <g key={y}>
          <circle cx="258" cy={y} r="10" className="fill-muted" />
          <Glyph icon={Cpu} x={258} y={y} size={11} />
          <Bar x={276} y={y - 6} w={w} tone="strong" />
          <Bar x={276} y={y + 3} w={44} />
          <Toggle y={y} on={"on" in rest ? rest.on : undefined} />
        </g>
      ))}

      <Route
        d="M426 110 C 450 110, 466 110, 490 110"
        end={[490, 110]}
        dur={D}
        from={0.38}
        to={0.52}
      >
        <Parcel icon={Cpu} />
      </Route>
      <Tile x={514} y={110} size={48} icon={Bot} iconClassName="text-primary" />
      <Done x={536} y={88} r={7} dur={D} at={0.55} />
    </Scene>
  );
}
