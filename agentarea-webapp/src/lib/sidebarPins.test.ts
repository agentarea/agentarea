import { describe, expect, it } from "vitest";
import {
  appPin,
  isPagePath,
  pagePin,
  pinnedItems,
  pinsOf,
  tileOf,
  togglePin,
} from "./sidebarPins";

const board = {
  instanceId: "0b6d3c1e-2f4a-4c8e-9d7b-1a2b3c4d5e6f",
  toolName: "show_board",
  title: "Board",
};
const chart = {
  instanceId: "1c7e4d2f-3a5b-4d9f-8e0c-2b3c4d5e6f70",
  toolName: "chart",
};

describe("what is pinned in the sidebar", () => {
  it("names apps by title and pages by file name, in the person's order, each with its link", () => {
    const pins = [
      appPin(chart),
      pagePin("отчёты/Пульт.html"),
      appPin(board),
      pagePin("Q&A 50%.HTM"),
    ];
    expect(
      pinnedItems(pins, [board, chart]).map(({ title, url }) => [title, url])
    ).toEqual([
      ["chart", `/apps/${chart.instanceId}/chart`],
      [
        "Пульт",
        `/pages/${encodeURIComponent("отчёты")}/${encodeURIComponent("Пульт.html")}`,
      ],
      ["Board", `/apps/${board.instanceId}/show_board`],
      ["Q&A 50%", "/pages/Q%26A%2050%25.HTM"],
    ]);
  });

  it("opens an app that has a slug by it, and pins it by its id", () => {
    const named = { ...board, slug: "our-board" };
    expect(appPin(named)).toEqual(appPin(board));
    expect(pinnedItems([appPin(board)], [named])[0].url).toBe(
      "/apps/our-board/show_board"
    );
  });

  it("leaves out an app that is gone", () => {
    expect(
      pinnedItems([appPin(board), { kind: "app", ref: "gone/app" }], [board])
    ).toHaveLength(1);
  });

  it("pins at the end and unpins in place, sending only what the API keeps", () => {
    const a = { ...appPin(board), place: "sidebar" as const };
    const b = { ...pagePin("Пульт.html"), place: "sidebar" as const };
    expect(togglePin([appPin(board)], b)).toEqual([a, b]);
    expect(togglePin(pinnedItems([a, b], [board]), appPin(board))).toEqual([b]);
  });

  it("keeps each place apart and shows nothing twice in one", () => {
    const inMenu = appPin(board);
    const onDashboard = { ...appPin(board), place: "dashboard" as const };
    expect(togglePin([inMenu], onDashboard)).toHaveLength(2);
    const page = { ...pagePin("a.html"), place: "dashboard" as const };
    expect(
      pinsOf("dashboard", [onDashboard], [inMenu, page, onDashboard])
    ).toEqual([onDashboard, page]);
    expect(pinsOf("sidebar", [], [inMenu, onDashboard])).toEqual([inMenu]);
  });

  it("shows an app by its small view, a pinned screen by itself, the rest by name", () => {
    const app = { resourceUri: "ui://app/index.html", standalone: true };
    const page = { id: "a", version: "3" };
    expect(tileOf({ ...app, page, tileUri: "ui://app/tile.html" })).toEqual({
      uri: "ui://app/tile.html",
      page,
      tall: false,
    });
    expect(
      tileOf({
        resourceUri: "ui://app/week.html",
        standalone: false,
        page,
      })
    ).toEqual({ uri: "ui://app/week.html", page, tall: true });
    expect(tileOf({ ...app, page })).toBeNull();
    expect(tileOf(app)).toBeNull();
  });

  it("takes only HTML files for pages", () => {
    expect(isPagePath("a/b.html")).toBe(true);
    expect(isPagePath("b.HTM")).toBe(true);
    expect(isPagePath("a/.html")).toBe(false);
    expect(isPagePath("b.md")).toBe(false);
  });
});
