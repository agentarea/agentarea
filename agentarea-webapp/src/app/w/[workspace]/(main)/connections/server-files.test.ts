import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import {
  keepsFiles,
  packServerFiles,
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

describe("packServerFiles", () => {
  it("packs files another tar reads", () => {
    const zeros = new Uint8Array(2048);
    const read = unpack(
      packServerFiles([
        file("launch.json", bytes("{}")),
        file("заметка.txt", bytes("привет")),
        file("zeros.bin", zeros),
      ])
    );
    expect(read("launch.json").toString()).toBe("{}");
    expect(read("заметка.txt").toString()).toBe("привет");
    expect(read("zeros.bin")).toHaveLength(zeros.length);
  });

  it("refuses a name the format cannot hold", () => {
    expect(() =>
      packServerFiles([file("x".repeat(101), bytes(""))])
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
