"use client";

import { FileText } from "lucide-react";
import { Bar, Card, Glyph, Lifted, Loop, Scene } from "./kit";

const D = 1.2;
const LINES = [96, 116, 136, 156] as const;

/** An open file with nothing in it: line numbers, and a cursor blinking on line one. */
export default function EmptyFileScene() {
  return (
    <Scene>
      <Lifted>
        <Card x={150} y={40} w={280} h={144} />
      </Lifted>
      <Glyph
        icon={FileText}
        x={170}
        y={58}
        size={11}
        className="text-primary"
      />
      <Bar x={182} y={55.5} w={64} h={5} tone="strong" />
      <line x1="150" y1="74" x2="430" y2="74" className="stroke-border" />
      <line x1="186" y1="74" x2="186" y2="184" className="stroke-border" />

      {LINES.map((y, i) => (
        <Bar key={y} x={164} y={y - 2} w={i === 0 ? 6 : 8} h={4} tone="faint" />
      ))}
      {/* Where the first line would start: only the cursor. */}
      <rect
        x="198"
        y={LINES[0] - 8}
        width="2"
        height="16"
        rx="1"
        className="fill-primary"
      >
        <Loop
          attr="opacity"
          values={[1, 1, 0, 0]}
          times={[0, 0.5, 0.52, 1]}
          dur={D}
        />
      </rect>
    </Scene>
  );
}
