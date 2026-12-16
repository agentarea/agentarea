// An agent's face: an 8×8 pixel robot head drawn from its id, so the same agent
// looks the same everywhere and two agents rarely look alike. Only the left
// half is chosen; the right one mirrors it. Eyes and mouth are gaps cut out of
// the head, so the sprite is one colour on whatever tile it sits on.

import { stableHash } from "@/lib/avatar-hue";

export const SPRITE_CELLS = 8;

/** Rows of the left half, "#" filled: antennas take rows 0–1, the head 2–7. */
const ANTENNAS: readonly string[][] = [
  ["....", "...."],
  ["...#", "...#"],
  ["..##", "...#"],
  [".#..", ".#.."],
  ["#...", ".#.."],
];

const HEADS: readonly string[][] = [
  ["####", "####", "####", "####", "####", "####"],
  [".###", "####", "####", "####", "####", ".###"],
  [".###", ".###", "####", "####", ".###", ".###"],
  ["####", "####", "####", "####", ".###", "..##"],
];

/** Cells cut out of the left half, as [row, column]. Eyes sit on row 4. */
const EYES: readonly [number, number][][] = [
  [[4, 1]],
  [[4, 2]],
  [
    [3, 1],
    [4, 1],
  ],
  [
    [4, 1],
    [4, 2],
    [4, 3],
  ],
  [
    [3, 1],
    [3, 2],
    [4, 1],
    [4, 2],
  ],
];

const MOUTHS: readonly [number, number][][] = [
  [],
  [
    [6, 2],
    [6, 3],
  ],
  [[6, 3]],
  [
    [6, 1],
    [6, 3],
  ],
];

/** mulberry32: a small seeded generator, so one id always picks the same parts. */
function seeded(seed: string): () => number {
  let a = stableHash(seed);
  return () => {
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

function pick<T>(next: () => number, parts: readonly T[]): T {
  return parts[Math.floor(next() * parts.length)];
}

/** The face of `seed` (an agent's id), row by row, true where a pixel is lit. */
export function agentSprite(seed: string): boolean[][] {
  const next = seeded(`sprite:${seed}`);
  const half = [...pick(next, ANTENNAS), ...pick(next, HEADS)].map((row) =>
    row.split("").map((c) => c === "#")
  );
  for (const [row, col] of [...pick(next, EYES), ...pick(next, MOUTHS)]) {
    half[row][col] = false;
  }
  return half.map((row) => [...row, ...[...row].reverse()]);
}

/**
 * Screen pixels per sprite cell on a tile of `size`: a whole number, so every
 * edge stays sharp, with the sprite filling about 72% of the tile.
 */
export function spriteCell(size: number): number {
  return Math.max(1, Math.round((size * 0.72) / SPRITE_CELLS));
}
