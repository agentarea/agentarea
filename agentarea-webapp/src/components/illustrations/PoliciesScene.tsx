"use client";

import { Bot, Clock, Mail, Search, Trash2, X } from "lucide-react";
import {
  Appear,
  Bar,
  Card,
  Done,
  Glyph,
  Lifted,
  Parcel,
  Route,
  Scene,
  Tile,
} from "./kit";

const D = 6;

/** The policy's three answers: let it through, ask a person first, stop it. */
const RULES = [
  {
    y: 90,
    pill: "fill-status-success",
    tool: Search,
    w: 64,
    from: 0.2,
  },
  {
    y: 124,
    pill: "fill-status-attention",
    tool: Mail,
    w: 76,
    from: 0.3,
  },
  {
    y: 158,
    pill: "fill-status-danger",
    tool: Trash2,
    w: 58,
  },
] as const;

/** An agent's calls pass through a policy: one is allowed, one waits for approval, one is denied. */
export default function PoliciesScene() {
  return (
    <Scene>
      <Tile x={76} y={110} size={48} icon={Bot} iconClassName="text-link" />
      <Route
        d="M100 110 C 140 110, 160 110, 196 110"
        end={[196, 110]}
        dur={D}
        from={0.04}
        to={0.16}
      >
        <Parcel />
      </Route>

      <Lifted>
        <Card x={196} y={36} w={190} h={148} />
      </Lifted>
      <Bar x={212} y={49} w={56} h={6} tone="strong" />
      <line x1="196" y1="66" x2="386" y2="66" className="stroke-border" />

      {RULES.map((rule) => {
        const { y, pill, tool, w } = rule;
        const allowed = "from" in rule;
        const from = allowed ? rule.from : 0.42;
        const to = from + 0.14;
        return (
          <g key={y}>
            <rect
              x="212"
              y={y - 8}
              width="44"
              height="16"
              rx="8"
              className={pill}
              opacity="0.16"
            />
            <rect
              x="222"
              y={y - 1.5}
              width="24"
              height="3"
              rx="1.5"
              className={pill}
              opacity="0.9"
            />
            <Bar x={268} y={y - 6} w={w} tone="strong" />
            <Bar x={268} y={y + 3} w={44} />

            <Route
              d={`M386 ${y} C 410 ${y}, 420 ${y}, 448 ${y}`}
              end={allowed ? [448, y] : undefined}
              dur={D}
              from={from}
              to={to}
              faint={!allowed}
            >
              {allowed ? <Parcel /> : undefined}
            </Route>
            <g opacity={allowed ? 1 : 0.5}>
              <Tile x={468} y={y} size={36} icon={tool} />
            </g>
          </g>
        );
      })}

      {/* Allowed: it runs. */}
      <Done x={486} y={76} r={6} dur={D} at={0.36} />
      {/* Approval: it waits for a person. */}
      <Appear at={0.46} dur={D}>
        <circle cx="486" cy="108" r="6" className="fill-status-attention" />
        <Glyph
          icon={Clock}
          x={486}
          y={108}
          size={8}
          className="text-primary-foreground"
          strokeWidth={2.75}
        />
      </Appear>
      {/* Denied: it never leaves the policy. */}
      <Appear at={0.42} dur={D}>
        <circle cx="386" cy="158" r="7" className="fill-status-danger" />
        <Glyph
          icon={X}
          x={386}
          y={158}
          size={9}
          className="text-primary-foreground"
          strokeWidth={3}
        />
      </Appear>
    </Scene>
  );
}
