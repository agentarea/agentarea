"use client";

import { Bot, DollarSign, Globe, Receipt, Wallet } from "lucide-react";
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
  Tick,
  Tile,
} from "./kit";

const D = 6;
const PAID = 0.26;
const LOGGED = 0.46;

/** A paid service asks for payment; the agent pays from its wallet, and the payment lands in its history. */
export default function PaymentsScene() {
  return (
    <Scene>
      <Tile x={92} y={94} size={48} icon={Bot} iconClassName="text-link" />
      <Lifted>
        <rect
          x="58"
          y="130"
          width="68"
          height="22"
          rx="11"
          className="fill-background stroke-border"
        />
      </Lifted>
      <Glyph
        icon={Wallet}
        x={72}
        y={141}
        size={11}
        className="text-status-success"
      />
      <Bar x={82} y={139} w={34} h={4} tone="strong" />

      <Route
        d="M116 94 C 170 94, 210 94, 262 94"
        end={[262, 94]}
        dur={D}
        from={0.06}
        to={PAID - 0.02}
      >
        <Parcel
          icon={DollarSign}
          className="fill-status-success"
          iconClassName="text-primary-foreground"
        />
      </Route>

      <Tile
        x={286}
        y={94}
        size={48}
        icon={Globe}
        iconClassName="text-link"
      />
      {/* 402: the service wants paying first; once paid, it serves. */}
      <Appear at={0} until={PAID} dur={D}>
        <rect
          x="290"
          y="62"
          width="30"
          height="14"
          rx="7"
          className="fill-status-attention"
        />
        <rect x="297" y="68" width="16" height="2.5" rx="1.25" fill="white" />
      </Appear>
      <Done x={306} y={70} r={7} dur={D} at={PAID} />

      <Route
        d="M310 108 C 350 120, 370 120, 402 120"
        end={[402, 120]}
        dur={D}
        from={PAID + 0.04}
        to={LOGGED - 0.02}
      >
        <Parcel icon={Receipt} />
      </Route>

      <Lifted>
        <Card x={402} y={46} w={142} h={136} />
      </Lifted>
      <Bar x={416} y={59} w={56} h={6} tone="strong" />
      <line x1="402" y1="76" x2="544" y2="76" className="stroke-border" />
      <Appear at={LOGGED} dur={D}>
        <Bar x={416} y={95} w={52} tone="strong" />
        <Bar x={490} y={95} w={26} tone="primary" />
        <Tick x={530} y={97} r={5} />
      </Appear>
      {[126, 156].map((y, i) => (
        <g key={y} opacity="0.55">
          <Bar x={416} y={y - 2} w={[44, 58][i]} tone="strong" />
          <Bar x={490} y={y - 2} w={[22, 30][i]} tone="soft" />
          <Tick x={530} y={y} r={5} />
        </g>
      ))}
    </Scene>
  );
}
