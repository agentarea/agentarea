import { describe, expect, it } from "vitest";
import { agentSprite, SPRITE_CELLS, spriteCell } from "./agent-sprite";

const ids = Array.from({ length: 200 }, (_, i) => `agent-${i}`);

describe("agentSprite", () => {
  it("draws the same face for the same id", () => {
    expect(agentSprite("d6625cea-3c70")).toEqual(agentSprite("d6625cea-3c70"));
  });

  it("is a square grid mirrored down the middle", () => {
    for (const id of ids) {
      const grid = agentSprite(id);
      expect(grid).toHaveLength(SPRITE_CELLS);
      for (const row of grid) {
        expect(row).toHaveLength(SPRITE_CELLS);
        expect(row).toEqual([...row].reverse());
      }
    }
  });

  it("always has eyes cut out of a filled head", () => {
    for (const id of ids) {
      const eyes = agentSprite(id)[4];
      // The head's outer edge on the eye row stays filled; an eye is a gap inside it.
      const inside = eyes.slice(1, SPRITE_CELLS - 1);
      expect(inside.some((on) => !on)).toBe(true);
    }
  });

  it("tells neighbouring ids apart", () => {
    const faces = new Set(ids.map((id) => JSON.stringify(agentSprite(id))));
    expect(faces.size).toBeGreaterThan(ids.length * 0.6);
  });
});

describe("spriteCell", () => {
  it("gives every cell whole screen pixels at the avatar sizes", () => {
    expect([20, 24, 34, 36, 48, 50].map(spriteCell)).toEqual([
      2, 2, 3, 3, 4, 5,
    ]);
  });

  it("never goes below one pixel", () => {
    expect(spriteCell(4)).toBe(1);
  });
});
