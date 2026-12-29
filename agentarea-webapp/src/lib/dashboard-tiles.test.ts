import { describe, expect, it } from "vitest";
import type { McpAppEntry } from "@/lib/apps/mcp/tools";
import {
  allTiles,
  moveTile,
  putTile,
  tileOf,
  tilesIn,
  withDashboard,
} from "./dashboard-tiles";
import { appPin, pagePin } from "./sidebarPins";

const id = "0b6d3c1e-2f4a-4c8e-9d7b-1a2b3c4d5e6f";
const page = { id, version: "3", authorId: "u1" };
const shop: McpAppEntry = {
  instanceId: id,
  slug: "shop",
  instanceName: "Shop",
  toolName: "open",
  title: "Shop",
  description: "",
  resourceUri: "ui://app/index.html",
  requiresInput: false,
  standalone: true,
  builtFromFiles: true,
  page,
  tiles: [
    {
      name: "paid",
      title: "Paid",
      size: "small",
      resourceUri: "ui://app/paid.html",
      opens: "open",
    },
    {
      name: "last",
      title: "Last orders",
      size: "medium",
      resourceUri: "ui://app/last.html",
      opens: "money",
    },
  ],
};
const money: McpAppEntry = {
  ...shop,
  toolName: "money",
  title: "Money",
  resourceUri: "ui://app/money.html",
  standalone: false,
  tiles: undefined,
};
const board: McpAppEntry = {
  ...money,
  instanceId: "1c7e4d2f-3a5b-4d9f-8e0c-2b3c4d5e6f70",
  slug: null,
  toolName: "board",
  title: undefined,
  standalone: true,
  page: undefined,
};
const apps = [shop, money, board];

describe("what a dashboard shows", () => {
  it("draws an app by its first tile, one named apart by itself, a screen whole", () => {
    expect(tileOf(appPin(shop), apps)).toMatchObject({
      title: "Paid",
      size: "small",
      url: "/apps/shop/open",
      view: { uri: "ui://app/paid.html" },
    });
    expect(tileOf({ kind: "tile", ref: `${id}/last` }, apps)).toMatchObject({
      title: "Last orders",
      size: "medium",
      url: "/apps/shop/money",
    });
    expect(tileOf(appPin(money), apps)).toMatchObject({
      title: "Money",
      size: "large",
      view: { uri: "ui://app/money.html" },
    });
  });

  it("shows the rest by name and leaves out what is gone", () => {
    expect(tileOf(appPin(board), apps)).toMatchObject({
      title: "board",
      size: "small",
      view: undefined,
    });
    expect(tileOf(pagePin("a/Пульт.html"), apps)).toMatchObject({
      title: "Пульт",
      size: "small",
    });
    expect(tileOf({ kind: "tile", ref: `${id}/gone` }, apps)).toBeNull();
    expect(tileOf({ kind: "app", ref: "gone/open" }, apps)).toBeNull();
    expect(tileOf({ kind: "block", ref: "agents/small" }, apps)).toBeNull();
    expect(tileOf({ kind: "block", ref: "toString/small" }, apps)).toBeNull();
  });

  it("shows one tile once, however and for whomever it is pinned", () => {
    const place = "dashboard" as const;
    const { shared, mine } = tilesIn(
      place,
      [{ ...appPin(shop), place }],
      [
        { kind: "tile", ref: `${id}/paid`, place },
        { kind: "block", ref: "spend/small", place },
        { ...appPin(money), place: "sidebar" },
      ],
      apps
    );
    expect(shared.map((tile) => tile.key)).toEqual([`tile:${id}/paid`]);
    expect(mine.map((tile) => tile.key)).toEqual(["block:spend/small"]);
  });

  it("offers every block and tile, each under its own key", () => {
    const keys = allTiles(apps).map((tile) => tile.key);
    expect(new Set(keys).size).toBe(keys.length);
    expect(keys).toContain("block:attention/large");
    expect(keys).toContain(`tile:${id}/last`);
  });
});

describe("a dashboard nobody arranged", () => {
  const refs = (userId: string | null, mine = [appPin(board)]) =>
    withDashboard(mine, apps, userId).map((pin) => pin.ref);

  it("has the platform's tiles and the person's own apps", () => {
    expect(refs("u1")).toEqual([
      `${board.instanceId}/board`,
      "attention/medium",
      "spend/medium",
      `${id}/open`,
      "agents/medium",
      "schedule/medium",
    ]);
    expect(refs("u2")).not.toContain(`${id}/open`);
    expect(refs(null)).not.toContain(`${id}/open`);
  });

  it("stays as the person left it", () => {
    const mine = [
      {
        kind: "block" as const,
        ref: "spend/small",
        place: "dashboard" as const,
      },
    ];
    expect(withDashboard(mine, apps, "u1")).toEqual(mine);
  });
});

describe("arranging", () => {
  const at = { shared: ["s"], mine: ["a", "b", "c"] };

  it("moves a tile to another's place, within its own list", () => {
    expect(moveTile(at, "a", "c").mine).toEqual(["b", "c", "a"]);
    expect(moveTile(at, "c", "a").mine).toEqual(["c", "a", "b"]);
    expect(moveTile(at, "a", "s")).toEqual(at);
  });

  it("adds, takes off and gives to everyone", () => {
    expect(putTile(at, "d", "mine").mine).toEqual(["a", "b", "c", "d"]);
    expect(putTile(at, "b", null).mine).toEqual(["a", "c"]);
    expect(putTile(at, "b", "shared")).toEqual({
      shared: ["s", "b"],
      mine: ["a", "c"],
    });
  });
});
