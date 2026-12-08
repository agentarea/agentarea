"use client";

import { Boxes, Globe, Waypoints } from "lucide-react";
import { Bar, Card, Lifted, Parcel, Route, Scene, Tile } from "./kit";

const D = 6;

/** A container connection reaches the internet through a proxy, so it leaves from the proxy's address. */
export default function EgressScene() {
  return (
    <Scene>
      {/* The direct way out, unused once an exit is set. */}
      <path
        d="M110 150 C 220 196, 380 196, 480 150"
        fill="none"
        className="stroke-muted-foreground"
        strokeOpacity="0.2"
        strokeWidth="1.5"
        strokeDasharray="4 5"
      />

      <Route
        d="M132 110 C 180 110, 210 110, 250 110"
        end={[250, 110]}
        dur={D}
        from={0.06}
        to={0.26}
      >
        <Parcel />
      </Route>
      <Route
        d="M342 110 C 380 110, 410 110, 452 110"
        end={[452, 110]}
        dur={D}
        from={0.32}
        to={0.52}
      >
        <Parcel />
      </Route>

      <Tile
        x={106}
        y={110}
        size={52}
        icon={Boxes}
        iconClassName="text-sky-500"
      />
      <Bar x={84} y={146} w={44} tone="soft" />

      <Lifted>
        <Card x={250} y={74} w={92} h={72} rx={14} />
      </Lifted>
      <Tile
        x={296}
        y={98}
        size={30}
        icon={Waypoints}
        iconClassName="text-primary"
      />
      <rect
        x="262"
        y="122"
        width="68"
        height="14"
        rx="7"
        className="fill-primary"
        opacity="0.14"
      />
      <Bar x={272} y={127} w={48} h={4} tone="primary" />

      <Tile
        x={480}
        y={110}
        size={52}
        icon={Globe}
        iconClassName="text-emerald-600"
      />
    </Scene>
  );
}
