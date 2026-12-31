import { describe, expect, it } from "vitest";
import type { CodeToolFile } from "@/api/client/types.gen";
import { reachedFiles, withFile, withoutFile } from "./toolFiles";

const read = (path: string): CodeToolFile => ({ path, access: "read" });
const write = (path: string): CodeToolFile => ({ path, access: "write" });

const paths = [
  "context/product.md",
  "context/prices/2025.md",
  "context/prices/2026.md",
  "contexts/other.md",
  "wiki/index.md",
];

describe("files an agent is given", () => {
  it("a folder covers what is under it, not its namesake", () => {
    expect(reachedFiles([read("context/")], paths)).toEqual(paths.slice(0, 3));
  });

  it("a folder takes the place of what it covers, a file to save stays", () => {
    expect(
      withFile(
        [read("context/product.md"), write("context/prices/")],
        "context/"
      )
    ).toEqual([write("context/prices/"), read("context/")]);
    expect(withFile([read("context/")], "context/product.md")).toEqual([
      read("context/"),
    ]);
  });

  it("taking a file out of a given folder leaves the rest of the folder", () => {
    expect(
      withoutFile([write("context/")], "context/prices/2025.md", paths)
    ).toEqual([write("context/product.md"), write("context/prices/2026.md")]);
    expect(withoutFile([read("/")], "context/", paths)).toEqual([
      read("contexts/"),
      read("wiki/"),
    ]);
  });

  it("does not change the grants it was given", () => {
    const files = [read("wiki/"), write("/")];
    withoutFile(files, "context/", paths);
    expect(files).toEqual([read("wiki/"), write("/")]);
  });

  it("taking a folder takes what was given under it", () => {
    expect(
      withoutFile([read("context/prices/"), read("wiki/")], "context/", paths)
    ).toEqual([read("wiki/")]);
  });
});
