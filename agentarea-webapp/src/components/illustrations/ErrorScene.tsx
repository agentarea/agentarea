"use client";

import { RotateCw, Server, X } from "lucide-react";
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
  useScene,
} from "./kit";

const D = 6;
const BREAK = 0.3;
const MID = 336;

/** The retry mark beside the page, turning once the request has failed. */
function Retry() {
  const { moving } = useScene();
  return (
    <Appear at={BREAK + 0.08} dur={D}>
      <Lifted>
        <circle
          cx="214"
          cy="66"
          r="13"
          className="fill-background stroke-border"
        />
      </Lifted>
      <g>
        {moving && (
          <animateTransform
            attributeName="transform"
            type="rotate"
            from="0 214 66"
            to="360 214 66"
            dur="1.6s"
            repeatCount="indefinite"
          />
        )}
        <Glyph
          icon={RotateCw}
          x={214}
          y={66}
          size={13}
          className="text-link"
          strokeWidth={2.25}
        />
      </g>
    </Appear>
  );
}

/**
 * Any "couldn't load": the page asks, the line to the server breaks halfway,
 * and the retry turns. Meant for every failed load alike.
 */
export default function ErrorScene() {
  return (
    <Scene>
      <Lifted>
        <Card x={70} y={62} w={150} h={100} rx={14} />
      </Lifted>
      {/* What the page would hold, still unfilled. */}
      <Bar x={86} y={80} w={64} h={6} tone="faint" />
      {[100, 116, 132].map((y, i) => (
        <Bar key={y} x={86} y={y} w={[108, 86, 98][i]} h={5} tone="faint" />
      ))}

      <Route
        d={`M220 112 C 260 112, 300 112, ${MID} 112`}
        dur={D}
        from={0.06}
        to={BREAK}
        ring={false}
      >
        <Parcel />
      </Route>
      {/* Past the break the line goes dead. */}
      <path
        d={`M${MID + 12} 112 L 444 112`}
        fill="none"
        className="stroke-status-danger"
        strokeOpacity="0.35"
        strokeWidth="1.5"
        strokeDasharray="4 5"
        strokeLinecap="round"
      />
      <circle cx={MID + 6} cy="112" r="9" className="fill-status-danger" />
      <Glyph
        icon={X}
        x={MID + 6}
        y={112}
        size={10}
        className="text-primary-foreground"
        strokeWidth={3}
      />

      <g opacity="0.6">
        <Tile x={470} y={112} size={50} icon={Server} />
      </g>

      <Retry />
    </Scene>
  );
}
