"use client";

import { FileQuestion, House, Link2 } from "lucide-react";
import { Bar, Done, Glyph, Parcel, Route, Scene, Tile } from "./kit";

const D = 6;
const MISS = 0.24;

/**
 * Any "not found": a link leads to a page that is not there, and the way
 * back home is. Meant for every missing page, item or record alike.
 */
export default function NotFoundScene() {
  return (
    <Scene>
      <Tile
        x={84}
        y={110}
        size={48}
        icon={Link2}
        iconClassName="text-primary"
      />
      <Route
        d="M108 110 C 150 110, 180 96, 216 96"
        end={[216, 96]}
        dur={D}
        from={0.04}
        to={MISS}
      >
        <Parcel />
      </Route>

      {/* The page the link points at: only its outline is there. */}
      <rect
        x="216"
        y="50"
        width="148"
        height="120"
        rx="14"
        fill="none"
        className="stroke-muted-foreground"
        strokeOpacity="0.45"
        strokeWidth="1.5"
        strokeDasharray="6 6"
      />
      <Glyph
        icon={FileQuestion}
        x={290}
        y={98}
        size={28}
        className="text-muted-foreground"
        opacity={0.6}
      />
      <Bar x={256} y={128} w={68} tone="faint" />
      <Bar x={268} y={140} w={44} tone="faint" />

      <Route
        d="M364 110 C 400 110, 420 124, 454 124"
        end={[454, 124]}
        dur={D}
        from={MISS + 0.1}
        to={MISS + 0.28}
      >
        <Parcel />
      </Route>
      <Tile
        x={480}
        y={124}
        size={52}
        icon={House}
        iconClassName="text-emerald-600"
      />
      <Done x={504} y={100} r={7} dur={D} at={MISS + 0.3} />
    </Scene>
  );
}
