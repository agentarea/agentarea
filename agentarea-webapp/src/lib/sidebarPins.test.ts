import { describe, expect, it } from "vitest";
import { appPinRef, pinnedApps, togglePin } from "./sidebarPins";

const board = {
  instanceId: "0b6d3c1e-2f4a-4c8e-9d7b-1a2b3c4d5e6f",
  toolName: "show_board",
  title: "Board",
};
const chart = {
  instanceId: "1c7e4d2f-3a5b-4d9f-8e0c-2b3c4d5e6f70",
  toolName: "chart",
};

describe("pinned apps in the sidebar", () => {
  it("names each pinned app by its title, in the person's order, linking to it", () => {
    const pins = [appPinRef(chart), appPinRef(board)];
    expect(pinnedApps(pins, [board, chart])).toEqual([
      {
        ref: appPinRef(chart),
        title: "chart",
        url: `/apps/${chart.instanceId}/chart`,
      },
      {
        ref: appPinRef(board),
        title: "Board",
        url: `/apps/${board.instanceId}/show_board`,
      },
    ]);
  });

  it("leaves out an app that is gone", () => {
    expect(pinnedApps([appPinRef(board), "gone/app"], [board])).toHaveLength(1);
  });

  it("pins an app at the end and unpins it in place", () => {
    const a = appPinRef(board);
    const b = appPinRef(chart);
    expect(togglePin([a], b)).toEqual([a, b]);
    expect(togglePin([a, b], a)).toEqual([b]);
  });
});
