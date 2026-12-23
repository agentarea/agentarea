"use client";

import { Lock, LockOpen, ShieldCheck, UserRound } from "lucide-react";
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

const D = 7;
const ASK = 0.22;
const OPEN = 0.5;

/** Locked until the admin's answer lands; still, it stays locked, as the page is. */
function LockBadge() {
  const { moving } = useScene();
  return (
    <g>
      <Appear at={0} until={OPEN} dur={D}>
        <circle cx="528" cy="78" r="11" className="fill-status-attention" />
        <Glyph
          icon={Lock}
          x={528}
          y={78}
          size={11}
          className="text-primary-foreground"
          strokeWidth={2.5}
        />
      </Appear>
      {moving && (
        <Appear at={OPEN} dur={D}>
          <circle cx="528" cy="78" r="11" className="fill-status-success" />
          <Glyph
            icon={LockOpen}
            x={528}
            y={78}
            size={11}
            className="text-primary-foreground"
            strokeWidth={2.5}
          />
        </Appear>
      )}
    </g>
  );
}

/** A member reaches a locked area; an admin opens it for them. */
export default function AdminOnlyScene() {
  return (
    <Scene>
      <Tile
        x={96}
        y={110}
        size={48}
        icon={UserRound}
        iconClassName="text-link"
      />

      {/* The member asks an admin… */}
      <Route
        d="M120 98 C 170 70, 220 56, 268 56"
        end={[268, 56]}
        dur={D}
        from={0.04}
        to={ASK}
        faint
      >
        <Parcel />
      </Route>
      <Tile
        x={292}
        y={56}
        size={44}
        icon={ShieldCheck}
        iconClassName="text-link"
      />
      {/* …and the admin opens the area. */}
      <Route
        d="M314 66 C 350 84, 370 96, 390 104"
        end={[390, 104]}
        dur={D}
        from={ASK + 0.06}
        to={OPEN}
      >
        <Parcel icon={LockOpen} />
      </Route>

      <path
        d="M120 116 C 220 140, 330 140, 390 128"
        fill="none"
        className="stroke-muted-foreground"
        strokeOpacity="0.25"
        strokeWidth="1.5"
        strokeDasharray="4 5"
      />

      <Lifted>
        <Card x={390} y={70} w={150} h={96} rx={14} />
      </Lifted>
      <Bar x={406} y={86} w={60} h={6} tone="strong" />
      {[106, 122, 138].map((y, i) => (
        <Bar key={y} x={406} y={y} w={[110, 86, 98][i]} h={5} tone="faint" />
      ))}
      <LockBadge />
    </Scene>
  );
}
