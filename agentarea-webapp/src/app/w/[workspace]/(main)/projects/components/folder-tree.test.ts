import { describe, expect, it } from "vitest";
import { folderRows, visibleFolderRows, type FolderLike } from "./folder-tree";

const folder = (
  id: string,
  parent: string | null,
  at: string | null,
  name = id
): FolderLike => ({
  id,
  name,
  description: null,
  parent_project_id: parent,
  last_activity_at: at,
});

const names = (rows: ReturnType<typeof folderRows>) =>
  rows.map((row) => `${"-".repeat(row.depth)}${row.folder.id}`);

describe("folderRows", () => {
  it("puts subfolders under their parent, busiest first", () => {
    const rows = folderRows([
      folder("org", null, null),
      folder("ops", "org", "2026-12-01T00:00:00Z"),
      folder("dev", "org", "2026-12-06T00:00:00Z"),
      folder("growth", null, "2026-12-05T00:00:00Z"),
    ]);
    expect(names(rows)).toEqual(["org", "-dev", "-ops", "growth"]);
  });

  it("dates a parent by its busiest subfolder", () => {
    const rows = folderRows([
      folder("org", null, "2026-11-01T00:00:00Z"),
      folder("dev", "org", "2026-12-06T00:00:00Z"),
    ]);
    expect(rows[0].activity).toBe("2026-12-06T00:00:00Z");
    expect(rows[0].children).toBe(1);
  });

  it("shows a subfolder whose parent is out of reach at the top", () => {
    expect(names(folderRows([folder("dev", "hidden", null)]))).toEqual(["dev"]);
  });

  it("keeps the path to a folder the search finds", () => {
    const rows = folderRows(
      [
        folder("org", null, null, "Организация"),
        folder("dev", "org", null, "Разработка"),
        folder("ops", "org", null, "Операции"),
        folder("growth", null, null, "Growth"),
      ],
      "разраб"
    );
    expect(names(rows)).toEqual(["org", "-dev"]);
  });
});

describe("visibleFolderRows", () => {
  const rows = [
    { id: "org", depth: 0 },
    { id: "dev", depth: 1 },
    { id: "api", depth: 2 },
    { id: "ops", depth: 1 },
    { id: "growth", depth: 0 },
  ];
  const ids = (list: typeof rows) => list.map((row) => row.id);

  it("hides everything under a collapsed folder, and only that", () => {
    expect(ids(visibleFolderRows(rows, new Set(["org"])))).toEqual([
      "org",
      "growth",
    ]);
    expect(ids(visibleFolderRows(rows, new Set(["dev"])))).toEqual([
      "org",
      "dev",
      "ops",
      "growth",
    ]);
  });
});
