"use client";

import { Radio } from "lucide-react";
import {
  Appear,
  Bar,
  Card,
  Glyph,
  Lifted,
  Parcel,
  Route,
  Scene,
  Typing,
  Window,
} from "./kit";

const D = 7;

function Stream({
  x,
  rows,
  dot,
}: {
  x: number;
  rows: ReadonlyArray<{ y: number; w: number; at?: number }>;
  dot: string;
}) {
  return (
    <g>
      <Lifted>
        <Card x={x} y={56} w={140} h={112} rx={12} />
      </Lifted>
      <Glyph icon={Radio} x={x + 18} y={74} size={11} />
      <Bar x={x + 30} y={71} w={56} h={6} tone="strong" />
      <line x1={x} y1="88" x2={x + 140} y2="88" className="stroke-border" />
      {rows.map(({ y, w, at }) => {
        const row = (
          <g key={y}>
            <circle cx={x + 18} cy={y} r="3.5" className={dot} />
            <Bar x={x + 30} y={y - 2.5} w={w} h={5} tone="strong" />
          </g>
        );
        return at === undefined ? (
          row
        ) : (
          <Appear key={y} at={at} dur={D}>
            {row}
          </Appear>
        );
      })}
    </g>
  );
}

/** Code an agent wrote reads this stream's events and writes new ones onto another stream. */
export default function ProcessorsScene() {
  return (
    <Scene>
      <Stream
        x={36}
        dot="fill-sky-500"
        rows={[
          { y: 106, w: 84 },
          { y: 126, w: 62 },
          { y: 146, w: 76 },
        ]}
      />

      <Route
        d="M176 112 C 196 112, 206 112, 222 112"
        end={[222, 112]}
        dur={D}
        from={0.06}
        to={0.2}
      >
        <Parcel />
      </Route>

      <Lifted>
        <Window x={222} y={70} w={136} h={84} />
      </Lifted>
      <Typing
        x={234}
        y={96}
        widths={[70, 96, 54, 84]}
        dur={D}
        at={0.2}
        gap={12}
        accent="#a78bfa"
      />

      <Route
        d="M358 112 C 374 112, 384 112, 404 112"
        end={[404, 112]}
        dur={D}
        from={0.42}
        to={0.56}
      >
        <Parcel className="fill-violet-500" />
      </Route>

      <Stream
        x={404}
        dot="fill-violet-500"
        rows={[
          { y: 106, w: 72, at: 0.56 },
          { y: 126, w: 88 },
          { y: 146, w: 60 },
        ]}
      />
    </Scene>
  );
}
