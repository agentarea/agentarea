"use client";

import { Globe, X, type LucideIcon } from "lucide-react";
import { ENTITY_ICONS } from "@/lib/entity-icons";
import { Appear, Glyph, Parcel, Route, Scene, Tile } from "./kit";

const D = 7;

/** Each link in turn: what starts the agent, what it reaches, who talks to it. */
const LINKS: {
  d: string;
  end: [number, number];
  from: number;
  icon: LucideIcon;
}[] = [
  {
    d: "M170 68 C 220 80, 240 100, 262 104",
    end: [262, 104],
    from: 0.04,
    icon: ENTITY_ICONS.trigger,
  },
  {
    d: "M318 104 C 350 90, 380 72, 410 68",
    end: [410, 68],
    from: 0.2,
    icon: ENTITY_ICONS.tool,
  },
  {
    d: "M318 116 C 350 130, 380 148, 410 152",
    end: [410, 152],
    from: 0.36,
    icon: ENTITY_ICONS.skill,
  },
  {
    d: "M170 152 C 220 140, 240 120, 262 116",
    end: [262, 116],
    from: 0.52,
    icon: ENTITY_ICONS.person,
  },
];

/** An agent at the centre of what it is wired to; one link a policy refuses. */
export default function NetworkScene() {
  return (
    <Scene>
      {LINKS.map(({ d, end, from, icon }) => (
        <Route key={d} d={d} end={end} dur={D} from={from} to={from + 0.14}>
          <Parcel icon={icon} />
        </Route>
      ))}

      {/* Denied: drawn, but nothing crosses it. */}
      <path
        d="M318 110 L 498 110"
        className="stroke-status-danger"
        strokeOpacity="0.45"
        strokeWidth="1.5"
        strokeDasharray="4 5"
        strokeLinecap="round"
        fill="none"
      />
      <Appear at={0.7} dur={D}>
        <circle cx="458" cy="110" r="7" className="fill-status-danger" />
        <Glyph
          icon={X}
          x={458}
          y={110}
          size={9}
          className="text-primary-foreground"
          strokeWidth={3}
        />
      </Appear>
      <g opacity="0.5">
        <Tile x={520} y={110} size={40} icon={Globe} />
      </g>

      <Tile
        x={150}
        y={60}
        size={40}
        icon={ENTITY_ICONS.trigger}
        iconClassName="text-status-attention"
      />
      <Tile
        x={150}
        y={160}
        size={40}
        icon={ENTITY_ICONS.person}
        iconClassName="text-link"
      />
      <Tile
        x={430}
        y={60}
        size={40}
        icon={ENTITY_ICONS.mcp}
        iconClassName="text-status-success"
      />
      <Tile
        x={430}
        y={160}
        size={40}
        icon={ENTITY_ICONS.skill}
        iconClassName="text-link"
      />
      <Tile
        x={290}
        y={110}
        size={56}
        icon={ENTITY_ICONS.agent}
        iconClassName="text-link"
      />
    </Scene>
  );
}
