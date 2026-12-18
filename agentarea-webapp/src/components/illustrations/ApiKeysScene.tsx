"use client";

import { KeyRound } from "lucide-react";
import {
  Appear,
  Bar,
  Card,
  Done,
  Hub,
  Lifted,
  Parcel,
  Route,
  Scene,
  Typing,
  Window,
} from "./kit";

const D = 6;

/** A script signs in with a key, starts a task over the API, and reads the result back. */
export default function ApiKeysScene() {
  return (
    <Scene>
      <Lifted>
        <Window x={36} y={62} w={190} h={104} />
      </Lifted>
      <Typing
        x={48}
        y={88}
        widths={[96, 150, 120, 70]}
        dur={D}
        at={0.02}
        gap={14}
        accent="hsl(var(--link))"
        bullet="hsl(var(--status-success))"
      />

      <Route
        d="M226 112 C 250 112, 262 110, 290 110"
        end={[290, 110]}
        dur={D}
        from={0.18}
        to={0.32}
      >
        <Parcel icon={KeyRound} />
      </Route>
      <Hub x={318} y={104} size={54} />

      <Route
        d="M346 104 C 370 104, 380 104, 404 104"
        end={[404, 104]}
        dur={D}
        from={0.36}
        to={0.5}
      >
        <Parcel />
      </Route>
      <Lifted>
        <Card x={404} y={58} w={140} h={94} />
      </Lifted>
      {[78, 104, 130].map((y, i) => (
        <Appear key={y} at={0.5 + i * 0.05} dur={D}>
          <Bar x={420} y={y - 3} w={[78, 64, 84][i]} h={6} tone="strong" />
          <Done x={524} y={y} r={6} dur={D} at={0.5 + i * 0.05} />
        </Appear>
      ))}
    </Scene>
  );
}
