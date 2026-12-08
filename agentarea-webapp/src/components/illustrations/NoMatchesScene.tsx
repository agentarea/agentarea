"use client";

import { Search, X } from "lucide-react";
import {
  Appear,
  Bar,
  Card,
  Glyph,
  Lifted,
  Loop,
  Scene,
  Typing,
  useScene,
} from "./kit";

const D = 6;
const ROWS = [96, 120, 144, 168] as const;
const WIDTHS = [118, 92, 130, 84] as const;
/** When the lens leaves the first row and reaches the last. */
const START = 0.14;
const STEP = 0.18;
const END = START + STEP * (ROWS.length - 1);

/** The magnifier: drifts down the list, row by row, then goes back up. */
function Lens() {
  const { moving } = useScene();
  const travel = ROWS[ROWS.length - 1] - ROWS[0];
  return (
    <g>
      {moving && (
        <animateTransform
          attributeName="transform"
          type="translate"
          values={`0 0;0 0;0 ${travel};0 ${travel};0 0`}
          keyTimes={`0;${START};${END};0.95;1`}
          dur={`${D}s`}
          repeatCount="indefinite"
          calcMode="spline"
          keySplines="0 0 1 1;0.45 0 0.25 1;0 0 1 1;0.45 0 0.25 1"
        />
      )}
      <Lifted>
        <circle
          cx="318"
          cy={ROWS[0]}
          r="17"
          className="fill-background stroke-primary"
          strokeWidth="2.5"
          fillOpacity="0.75"
        />
      </Lifted>
      <line
        x1="330"
        y1={ROWS[0] + 12}
        x2="342"
        y2={ROWS[0] + 24}
        className="stroke-primary"
        strokeWidth="4"
        strokeLinecap="round"
      />
    </g>
  );
}

/**
 * Any "nothing matches": a search runs down the list and every row it
 * passes falls away. Meant for every search and filter alike.
 */
export default function NoMatchesScene() {
  return (
    <Scene>
      <Lifted>
        <Card x={170} y={36} w={240} h={152} />
      </Lifted>
      {/* The query being typed. */}
      <rect
        x="184"
        y="48"
        width="212"
        height="24"
        rx="8"
        className="fill-muted"
        opacity="0.7"
      />
      <Glyph icon={Search} x={198} y={60} size={11} />
      <Typing
        x={210}
        y={58}
        widths={[84]}
        dur={D}
        at={0.02}
        color="hsl(var(--foreground))"
      />
      <Appear at={END + 0.04} dur={D}>
        <circle
          cx="382"
          cy="60"
          r="7"
          className="fill-muted-foreground"
          opacity="0.35"
        />
        <Glyph
          icon={X}
          x={382}
          y={60}
          size={8}
          className="text-background"
          strokeWidth={3}
        />
      </Appear>

      {ROWS.map((y, i) => {
        const at = START + STEP * i;
        return (
          <g key={y}>
            <Loop
              attr="opacity"
              values={[1, 1, 0.25, 0.25, 1]}
              times={[0, at, at + 0.06, 0.95, 1]}
              dur={D}
            />
            <circle cx="196" cy={y} r="5" className="fill-muted" />
            <Bar x={210} y={y - 2.5} w={WIDTHS[i]} h={5} tone="strong" />
          </g>
        );
      })}

      <Lens />
    </Scene>
  );
}
