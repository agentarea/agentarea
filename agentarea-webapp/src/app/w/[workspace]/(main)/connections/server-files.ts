/**
 * The files an MCP server keeps between runs (`json_spec.state`), which the
 * API takes and gives as one tar: added to in the browser, file by file.
 */

const BLOCK = 512;
const END = BLOCK * 2;
/** ustar holds a name of at most this many bytes without its prefix field. */
const MAX_NAME = 100;

/** The API's limit on what a server keeps. */
export const MAX_SERVER_FILES_BYTES = 40 * 1024 * 1024;

export class ServerFileNameError extends Error {}

/** Whether each task gets a copy of the server for itself. */
export function runsPerTask(
  serverSpec: Record<string, unknown> | null | undefined,
  instanceSpec: Record<string, unknown> | null | undefined
): boolean {
  return { ...serverSpec, ...instanceSpec }.per_task === true;
}

/** Whether a server with this spec keeps files between runs. */
export function keepsFiles(
  serverSpec: Record<string, unknown> | null | undefined,
  instanceSpec: Record<string, unknown> | null | undefined
): boolean {
  const state = { ...serverSpec, ...instanceSpec }.state;
  return (
    typeof state === "object" &&
    state !== null &&
    typeof (state as { path?: unknown }).path === "string"
  );
}

function padded(size: number): number {
  return Math.ceil(size / BLOCK) * BLOCK;
}

function header(name: string, size: number, modified: number): Uint8Array {
  const block = new Uint8Array(BLOCK);
  const encoder = new TextEncoder();
  const encoded = encoder.encode(name);
  if (encoded.length > MAX_NAME) throw new ServerFileNameError(name);
  const text = (value: string, at: number) =>
    block.set(encoder.encode(value), at);
  const octal = (value: number, width: number) =>
    `${value.toString(8).padStart(width - 1, "0")}\0`;
  block.set(encoded, 0);
  text(octal(0o600, 8), 100);
  text(octal(0, 8), 108);
  text(octal(0, 8), 116);
  text(octal(size, 12), 124);
  text(octal(Math.floor(modified / 1000), 12), 136);
  text("        ", 148);
  text("0", 156);
  text("ustar\u000000", 257);
  const sum = block.reduce((total, byte) => total + byte, 0);
  text(`${sum.toString(8).padStart(6, "0")}\0 `, 148);
  return block;
}

/** Where a tar's entries end and its closing zero blocks begin. */
function entriesEnd(archive: Uint8Array): number {
  let at = 0;
  while (at + BLOCK <= archive.length && archive[at] !== 0) {
    const size = new TextDecoder()
      .decode(archive.subarray(at + 124, at + 136))
      .replace(/\0.*$/, "")
      .trim();
    at += BLOCK + padded(parseInt(size || "0", 8));
  }
  return Math.min(at, archive.length);
}

export interface ServerFile {
  name: string;
  modified: number;
  body: Uint8Array;
}

/**
 * The archive with files added after its own entries: of two entries with
 * one name the later one is the file the server gets.
 */
export function addServerFiles(
  archive: Uint8Array,
  files: ServerFile[]
): Uint8Array<ArrayBuffer> {
  const kept = archive.subarray(0, entriesEnd(archive));
  const parts = files.map((file) => ({
    head: header(file.name, file.body.length, file.modified),
    body: file.body,
  }));
  const length = parts.reduce(
    (total, part) => total + BLOCK + padded(part.body.length),
    kept.length + END
  );
  const out = new Uint8Array(length);
  out.set(kept, 0);
  let at = kept.length;
  for (const part of parts) {
    out.set(part.head, at);
    out.set(part.body, at + BLOCK);
    at += BLOCK + padded(part.body.length);
  }
  return out;
}
