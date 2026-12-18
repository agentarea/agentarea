"use client";

import type { ReactNode } from "react";
import {
  Bot,
  Check,
  MessageCircleQuestion,
  ShieldAlert,
  type LucideIcon,
} from "lucide-react";
import {
  Appear,
  Bar,
  Card,
  Done,
  Glyph,
  Lifted,
  Loop,
  Parcel,
  Route,
  Scene,
  Tick,
  Tile,
} from "./kit";

const D = 6;

/** The moment the request lands, the moment it is approved. */
const ARRIVE = 0.22;
const APPROVE = 0.52;

function Row({
  y,
  icon,
  fill,
  text,
  children,
}: {
  y: number;
  icon: LucideIcon;
  /** Tailwind needs both class names spelled out to generate them. */
  fill: string;
  text: string;
  children?: ReactNode;
}) {
  return (
    <g>
      <circle cx="262" cy={y} r="11" className={fill} opacity="0.16" />
      <Glyph icon={icon} x={262} y={y} size={12} className={text} />
      <Bar x={282} y={y - 7} w={96} tone="strong" />
      <Bar x={282} y={y + 3} w={64} />
      {children}
    </g>
  );
}

/** An agent asks before it acts; the request lands in the inbox, is approved, and the answer goes back. */
export default function InboxScene() {
  return (
    <Scene>
      <Tile x={90} y={110} size={48} icon={Bot} iconClassName="text-link" />

      <Route
        d="M114 100 C 160 100, 190 82, 236 82"
        end={[236, 82]}
        dur={D}
        from={0.04}
        to={ARRIVE}
      >
        <Parcel icon={ShieldAlert} />
      </Route>
      <Route
        d="M236 104 C 190 104, 160 120, 114 120"
        end={[114, 120]}
        dur={D}
        from={APPROVE + 0.06}
        to={APPROVE + 0.24}
        faint
      >
        <Parcel
          icon={Check}
          className="fill-status-success"
          iconClassName="text-primary-foreground"
        />
      </Route>

      <Lifted>
        <Card x={236} y={26} w={298} h={172} />
      </Lifted>
      <Bar x={252} y={38} w={44} h={6} tone="strong" />
      <Appear at={ARRIVE} until={APPROVE + 0.04} dur={D}>
        <rect
          x="500"
          y="35"
          width="20"
          height="12"
          rx="6"
          className="fill-primary"
          opacity="0.85"
        />
        <rect x="506" y="40" width="8" height="2" rx="1" fill="white" />
      </Appear>
      <line x1="236" y1="56" x2="534" y2="56" className="stroke-border" />
      {[104, 150].map((y) => (
        <line
          key={y}
          x1="236"
          y1={y}
          x2="534"
          y2={y}
          className="stroke-border"
        />
      ))}

      {/* The new approval request. */}
      <Appear at={ARRIVE} dur={D}>
        <Row
          y={80}
          icon={ShieldAlert}
          fill="fill-status-attention"
          text="text-status-attention"
        >
          <Appear at={ARRIVE} until={APPROVE + 0.02} dur={D}>
            <rect
              x="444"
              y="72"
              width="36"
              height="16"
              rx="5"
              className="fill-primary"
            >
              <Loop
                attr="opacity"
                values={[1, 1, 0.55, 1, 1]}
                times={[0, APPROVE - 0.06, APPROVE - 0.03, APPROVE, 1]}
                dur={D}
              />
            </rect>
            <rect x="452" y="79" width="20" height="2" rx="1" fill="white" />
            <rect
              x="486"
              y="72"
              width="36"
              height="16"
              rx="5"
              className="fill-background stroke-border"
            />
            <Bar x={494} y={79} w={20} h={2} tone="soft" />
          </Appear>
        </Row>
      </Appear>
      <Done x={510} y={80} dur={D} at={APPROVE + 0.02} />

      {/* Others waiting and already answered. */}
      <Row
        y={127}
        icon={MessageCircleQuestion}
        fill="fill-primary"
        text="text-link"
      >
        <circle cx="510" cy="127" r="4" className="fill-primary" />
      </Row>
      <g opacity="0.6">
        <Row
          y={174}
          icon={ShieldAlert}
          fill="fill-muted-foreground"
          text="text-muted-foreground"
        >
          <Tick x={510} y={174} />
        </Row>
      </g>
    </Scene>
  );
}
