/**
 * The files an MCP server keeps between runs (`json_spec.state`), which the
 * API takes as one tar and gives to nobody.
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

export interface ServerFile {
  name: string;
  modified: number;
  body: Uint8Array;
}

/** A tar of the files. */
export function packServerFiles(files: ServerFile[]): Uint8Array<ArrayBuffer> {
  const parts = files.map((file) => ({
    head: header(file.name, file.body.length, file.modified),
    body: file.body,
  }));
  const length = parts.reduce(
    (total, part) => total + BLOCK + padded(part.body.length),
    END
  );
  const out = new Uint8Array(length);
  let at = 0;
  for (const part of parts) {
    out.set(part.head, at);
    out.set(part.body, at + BLOCK);
    at += BLOCK + padded(part.body.length);
  }
  return out;
}
