"use client";

import { FileText, Folder } from "lucide-react";
import { Appear, Bar, Card, Glyph, Lifted, Route, Scene, Typing } from "./kit";

const D = 6;
const PICK = 0.14;

const TREE = [
  { y: 70, icon: Folder, indent: 0, w: 56 },
  { y: 96, icon: FileText, indent: 14, w: 64 },
  { y: 122, icon: FileText, indent: 14, w: 50 },
  { y: 148, icon: Folder, indent: 0, w: 44 },
] as const;

/** A file picked in the tree opens beside it. */
export default function FilePickScene() {
  return (
    <Scene>
      <Lifted>
        <Card x={60} y={46} w={176} h={128} />
      </Lifted>
      <Appear at={PICK} dur={D}>
        <rect
          x="64"
          y="84"
          width="168"
          height="24"
          rx="7"
          className="fill-primary"
          opacity="0.08"
        />
        <rect
          x="64"
          y="88"
          width="3"
          height="16"
          rx="1.5"
          className="fill-primary"
        />
      </Appear>
      {TREE.map(({ y, icon, indent, w }) => (
        <g key={y}>
          <Glyph
            icon={icon}
            x={84 + indent}
            y={y}
            size={11}
            className={icon === Folder ? "text-status-attention" : undefined}
          />
          <Bar x={96 + indent} y={y - 2.5} w={w} h={5} tone="strong" />
        </g>
      ))}

      <Route
        d="M236 96 C 256 96, 262 96, 284 96"
        end={[284, 96]}
        dur={D}
        from={PICK}
        to={PICK + 0.08}
        ring={false}
        faint
      />

      <Lifted>
        <Card x={284} y={46} w={236} h={128} />
      </Lifted>
      <Appear at={PICK + 0.08} dur={D}>
        <Glyph
          icon={FileText}
          x={302}
          y={64}
          size={11}
          className="text-link"
        />
        <Bar x={314} y={61.5} w={64} h={5} tone="strong" />
        <line x1="284" y1="80" x2="520" y2="80" className="stroke-border" />
      </Appear>
      <Typing
        x={300}
        y={96}
        widths={[150, 186, 120, 170, 96]}
        dur={D}
        at={PICK + 0.12}
        gap={14}
        accent="hsl(var(--primary))"
      />
    </Scene>
  );
}
