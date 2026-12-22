import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import {
  addServerFiles,
  keepsFiles,
  ServerFileNameError,
} from "./server-files";

const bytes = (text: string) => new TextEncoder().encode(text);
const file = (name: string, body: Uint8Array) => ({ name, modified: 0, body });

/** Reads an archive with the system's tar, as another program would. */
function unpack(archive: Uint8Array) {
  const dir = mkdtempSync(join(tmpdir(), "server-files-"));
  writeFileSync(join(dir, "a.tar"), archive);
  execFileSync("tar", ["-xf", "a.tar"], { cwd: dir });
  return (name: string) => readFileSync(join(dir, name));
}

describe("addServerFiles", () => {
  it("adds to what is kept and replaces a file of the same name", () => {
    const zeros = new Uint8Array(2048);
    const first = addServerFiles(new Uint8Array(), [
      file("launch.json", bytes("old")),
      file("zeros.bin", zeros),
    ]);
    const read = unpack(
      addServerFiles(first, [
        file("launch.json", bytes("new")),
        file("заметка.txt", bytes("привет")),
      ])
    );
    expect(read("launch.json").toString()).toBe("new");
    expect(read("заметка.txt").toString()).toBe("привет");
    expect(read("zeros.bin")).toHaveLength(zeros.length);
  });

  it("adds after an archive another tar wrote", () => {
    const dir = mkdtempSync(join(tmpdir(), "server-files-"));
    writeFileSync(join(dir, "kept.txt"), "kept");
    const own = execFileSync("tar", ["-cf", "-", "kept.txt"], {
      cwd: dir,
      env: { ...process.env, COPYFILE_DISABLE: "1" },
    });
    const read = unpack(addServerFiles(own, [file("b", bytes("added"))]));
    expect(read("kept.txt").toString()).toBe("kept");
    expect(read("b").toString()).toBe("added");
  });

  it("refuses a name the format cannot hold", () => {
    expect(() =>
      addServerFiles(new Uint8Array(), [file("x".repeat(101), bytes(""))])
    ).toThrow(ServerFileNameError);
  });
});

it("a server keeps files when its spec names where", () => {
  expect(keepsFiles({ state: { path: "/state" } }, {})).toBe(true);
  expect(keepsFiles({ state: { path: "/state" } }, { state: null })).toBe(
    false
  );
  expect(keepsFiles(null, undefined)).toBe(false);
});
