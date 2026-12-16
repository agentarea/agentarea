"use client";

import {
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
  Route,
  Scene,
  Typing,
} from "./kit";

const D = 6;

/** The moment a row is picked, the moment it is approved. */
const PICK = 0.12;
const APPROVE = 0.62;

const ROWS: {
  y: number;
  icon: LucideIcon;
  fill: string;
  text: string;
}[] = [
  { y: 64, icon: ShieldAlert, fill: "fill-status-attention", text: "text-status-attention" },
  {
    y: 110,
    icon: MessageCircleQuestion,
    fill: "fill-primary",
    text: "text-link",
  },
  { y: 156, icon: ShieldAlert, fill: "fill-status-attention", text: "text-status-attention" },
];

/** A row picked from the list opens beside it, is read and answered. */
export default function InboxDetailScene() {
  return (
    <Scene>
      <Lifted>
        <Card x={40} y={40} w={196} h={140} />
      </Lifted>
      {[87, 133].map((y) => (
        <line
          key={y}
          x1="40"
          y1={y}
          x2="236"
          y2={y}
          className="stroke-border"
        />
      ))}
      {/* The selection lands on the first row and lets go once it is answered. */}
      <Appear at={PICK} until={APPROVE + 0.06} dur={D}>
        <rect
          x="44"
          y="44"
          width="188"
          height="40"
          rx="9"
          className="fill-primary"
          opacity="0.08"
        />
        <rect
          x="44"
          y="54"
          width="3"
          height="20"
          rx="1.5"
          className="fill-primary"
        />
      </Appear>
      {ROWS.map(({ y, icon, fill, text }) => (
        <g key={y}>
          <circle cx="66" cy={y} r="10" className={fill} opacity="0.16" />
          <Glyph icon={icon} x={66} y={y} size={11} className={text} />
          <Bar x={84} y={y - 6} w={90} tone="strong" />
          <Bar x={84} y={y + 3} w={58} />
        </g>
      ))}
      <circle cx="218" cy="64" r="3.5" className="fill-primary">
        <Loop
          attr="opacity"
          values={[1, 1, 0, 0]}
          times={[0, APPROVE, APPROVE + 0.03, 1]}
          dur={D}
        />
      </circle>
      <Done x={218} y={64} r={6} dur={D} at={APPROVE + 0.02} />

      <Route
        d="M236 64 C 262 64, 268 64, 292 64"
        end={[292, 64]}
        dur={D}
        from={PICK}
        to={PICK + 0.1}
        ring={false}
        faint
      />

      <Lifted>
        <Card x={292} y={26} w={248} h={168} />
      </Lifted>
      <Appear at={PICK + 0.1} dur={D}>
        <circle
          cx="314"
          cy="50"
          r="11"
          className="fill-status-attention"
          opacity="0.16"
        />
        <Glyph
          icon={ShieldAlert}
          x={314}
          y={50}
          size={12}
          className="text-status-attention"
        />
        <Bar x={332} y={43} w={120} h={6} tone="strong" />
        <Bar x={332} y={54} w={70} />
        <line x1="292" y1="72" x2="540" y2="72" className="stroke-border" />
        <rect
          x="306"
          y="84"
          width="220"
          height="46"
          rx="8"
          className="fill-muted"
          opacity="0.6"
        />
      </Appear>
      <Typing
        x={316}
        y={95}
        widths={[150, 180, 110]}
        dur={D}
        at={PICK + 0.14}
        gap={10}
      />
      <Appear at={PICK + 0.3} until={APPROVE + 0.02} dur={D}>
        <rect
          x="306"
          y="152"
          width="64"
          height="22"
          rx="6"
          className="fill-primary"
        >
          <Loop
            attr="opacity"
            values={[1, 1, 0.55, 1, 1]}
            times={[0, APPROVE - 0.06, APPROVE - 0.03, APPROVE, 1]}
            dur={D}
          />
        </rect>
        <rect x="320" y="162" width="36" height="2.5" rx="1.25" fill="white" />
        <rect
          x="378"
          y="152"
          width="64"
          height="22"
          rx="6"
          className="fill-background stroke-border"
        />
        <Bar x={392} y={161.5} w={36} h={3} tone="soft" />
      </Appear>
      <Appear at={APPROVE + 0.02} dur={D}>
        <Bar x={326} y={160.5} w={70} h={5} tone="soft" />
      </Appear>
      <Done x={313} y={163} dur={D} at={APPROVE + 0.02} />
    </Scene>
  );
}
