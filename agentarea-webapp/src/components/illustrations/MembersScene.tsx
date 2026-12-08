"use client";

import { Link2, UserRound } from "lucide-react";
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
} from "./kit";

const D = 6;

/** The owner already there, then the people who followed the link. */
const PEOPLE = [
  { y: 90, fill: "fill-primary", text: "text-primary", w: 70, owner: true },
  { y: 124, fill: "fill-violet-500", text: "text-violet-500", w: 84, at: 0.26 },
  {
    y: 158,
    fill: "fill-emerald-500",
    text: "text-emerald-600",
    w: 62,
    at: 0.46,
  },
] as const;

function Person({
  y,
  fill,
  text,
  w,
  owner,
}: {
  y: number;
  fill: string;
  text: string;
  w: number;
  owner?: boolean;
  /** When this person joins; read by the scene, not here. */
  at?: number;
}) {
  return (
    <g>
      <circle cx="324" cy={y} r="11" className={fill} opacity="0.16" />
      <Glyph icon={UserRound} x={324} y={y} size={12} className={text} />
      <Bar x={344} y={y - 6} w={w} tone="strong" />
      <Bar x={344} y={y + 3} w={52} />
      <rect
        x="468"
        y={y - 7}
        width="54"
        height="14"
        rx="7"
        className={owner ? "fill-primary" : "fill-muted"}
        opacity={owner ? 0.16 : 1}
      />
      <Bar x={480} y={y - 1.5} w={30} h={3} tone={owner ? "primary" : "soft"} />
    </g>
  );
}

/** An invite link goes out; the people who open it join the workspace's members. */
export default function MembersScene() {
  return (
    <Scene>
      <Lifted>
        <Card x={40} y={70} w={192} h={82} rx={14} />
      </Lifted>
      <Tile x={70} y={96} size={30} icon={Link2} iconClassName="text-primary" />
      <Bar x={92} y={90} w={80} h={6} tone="strong" />
      <Bar x={92} y={101} w={50} />
      <rect
        x="56"
        y="118"
        width="160"
        height="22"
        rx="7"
        className="fill-muted"
        opacity="0.7"
      />
      <Bar x={66} y={127} w={96} h={4} tone="soft" />
      <rect
        x="188"
        y="122"
        width="22"
        height="14"
        rx="5"
        className="fill-primary"
      />
      <rect x="194" y="128" width="10" height="2" rx="1" fill="white" />

      {PEOPLE.map((person) =>
        "at" in person ? (
          <Route
            key={person.y}
            d={`M232 110 C 268 110, 266 ${person.y}, 300 ${person.y}`}
            end={[300, person.y]}
            dur={D}
            from={person.at - 0.16}
            to={person.at}
          >
            <Parcel icon={UserRound} />
          </Route>
        ) : null
      )}

      <Lifted>
        <Card x={300} y={36} w={240} h={148} />
      </Lifted>
      <Bar x={316} y={49} w={64} h={6} tone="strong" />
      <line x1="300" y1="66" x2="540" y2="66" className="stroke-border" />
      {[107, 141].map((y) => (
        <line
          key={y}
          x1="300"
          y1={y}
          x2="540"
          y2={y}
          className="stroke-border"
        />
      ))}
      {PEOPLE.map((person) =>
        "at" in person ? (
          <Appear key={person.y} at={person.at} dur={D}>
            <Person {...person} />
          </Appear>
        ) : (
          <Person key={person.y} {...person} />
        )
      )}
    </Scene>
  );
}
