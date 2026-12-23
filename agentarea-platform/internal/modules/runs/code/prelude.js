// Runs /in/main.js once over the answers its tool calls already have, and prints one
// JSON reply: the calls that still need an answer, or how the script ended. The same
// script over a longer list of answers makes the same calls in the same order, because
// answers are given in the batches the calls were asked for in, and the clock and the
// random numbers are the job's.
import * as std from "qjs:std";
import * as os from "qjs:os";

// The script may change any global it sees; the prelude keeps the ones it answers with.
const { parse, stringify } = JSON;
const job = parse(std.loadFile("/in/job.json"));
const out = std.out, exit = std.exit, later = (f) => os.setTimeout(f, 0);
for (const k of ["std", "os", "bjson", "setTimeout", "setInterval", "clearTimeout", "clearInterval",
  "print", "scriptArgs", "navigator", "performance", "gc"]) delete globalThis[k];

const HostDate = Date;
globalThis.Date = class Date extends HostDate {
  constructor(...a) { if (a.length) super(...a); else super(job.now); }
  static now() { return job.now; }
};
let seed = job.now | 1;
Math.random = () => {
  seed ^= seed << 13; seed ^= seed >>> 17; seed ^= seed << 5;
  return (seed >>> 0) / 4294967296;
};

const source = std.loadFile("/in/main.js").split("\n");
const cut = (s) => (s.length > job.maxError ? s.slice(0, job.maxError) + "... [cut]" : s);
const describeError = (e) => {
  if (!(e instanceof Error)) return cut("thrown: " + show(e));
  const at = /main\.js:(\d+)/.exec(e.stack || "");
  const line = at ? (source[at[1] - 1] || "").trim().slice(0, 200) : "";
  return cut(`${e.name}: ${e.message}`) + (line ? `\n    at line ${at[1] - 1}: ${line}` : "");
};
const show = (v) => {
  if (typeof v === "string") return v;
  if (v instanceof Error) return describeError(v);
  try { return stringify(v) ?? String(v); } catch { return String(v); }
};
const logs = [];
let logged = 0;
const log = (...a) => {
  if (logged >= job.maxLog) return;
  const s = a.map(show).join(" ").slice(0, job.maxLog - logged);
  logged += s.length;
  logs.push(logged >= job.maxLog ? s + " [log cut]" : s);
};
globalThis.console = { log, info: log, warn: log, error: log, debug: log };

globalThis.ToolError = class ToolError extends Error {
  constructor(tool, message) { super(message); this.name = "ToolError"; this.tool = tool; }
};

let asked = 0, waiting = [], ended = null;
const call = (tool, args) => {
  if (args === null || (args !== undefined && typeof args !== "object") || Array.isArray(args))
    throw new TypeError(`${tool} takes one object of arguments`);
  const text = stringify(args ?? {});
  if (text.length > job.maxArgs)
    throw new RangeError(`the arguments of ${tool} take ${text.length} characters, more than the ${job.maxArgs} allowed`);
  const answer = new Promise((ok, no) => waiting.push({ n: asked++, tool, args: parse(text), ok, no }));
  answer.catch(() => {}); // a refusal the script reads later, or never, does not end it
  return answer;
};
const names = (o) => Object.keys(o).slice(0, 40).join(", ");
const closed = (o, missing) => new Proxy(Object.freeze(o), {
  get(t, k) {
    if (typeof k === "symbol" || k === "then" || k === "toJSON") return undefined;
    if (!Object.hasOwn(t, k)) throw new TypeError(missing(k));
    return t[k];
  },
});
const tools = {};
for (const [ns, methods] of Object.entries(job.api)) {
  const o = {};
  for (const [m, d] of Object.entries(methods)) o[m] = (args) => call(d.tool, args);
  tools[ns] = closed(o, (k) => `tools.${ns} has no ${k}; it has: ${names(o)}. Read describe("${ns}")`);
}
globalThis.tools = closed(tools, (k) => `there is no tools.${k}; there are: ${names(tools)}`);
globalThis.describe = (query = "") => {
  const words = String(query).toLowerCase().split(/[^\p{L}\p{N}]+/u).filter(Boolean);
  const found = [];
  for (const [ns, methods] of Object.entries(job.api))
    for (const [m, d] of Object.entries(methods)) {
      const name = `${ns} ${m}`.toLowerCase(), text = d.type.toLowerCase();
      let score = 0;
      for (const w of words) score += name.includes(w) ? 3 : text.includes(w) ? 2 : 0;
      if (!words.length || score) found.push([score, d.type]);
    }
  found.sort((a, b) => b[0] - a[0]);
  const top = found.slice(0, job.maxDescribed).map((f) => f[1]).join("\n");
  const more = found.length - job.maxDescribed;
  if (!found.length) return `nothing matches; the connections are: ${names(tools)}`;
  return more > 0 ? `${top}\n// ${more} more match; narrow the query` : top;
};

const reply = (o) => { out.puts(stringify({ ...o, logs })); out.flush(); exit(0); };
const settle = () => {
  if (!waiting.length)
    return reply(ended ?? { error: "the script waits for a promise nothing settles" });
  const batch = waiting;
  if (batch.at(-1).n >= job.answers.length)
    return reply({ pending: batch.filter((c) => c.n >= job.answers.length).map(({ n, tool, args }) => ({ n, tool, args })) });
  waiting = [];
  for (const c of batch) {
    const a = job.answers[c.n];
    if (a.tool !== c.tool) return reply({ diverged: `call ${c.n} was ${a.tool}, now it is ${c.tool}` });
    if (a.error !== undefined) c.no(new ToolError(c.tool, a.error)); else c.ok(a.value);
  }
  later(settle);
};

import("/in/main.js").then((m) => m.default()).then(
  (v) => {
    try { ended = { done: true, value: v === undefined ? undefined : stringify(v) }; }
    catch (e) { ended = { error: "the returned value is not JSON: " + describeError(e) }; }
  },
  (e) => { ended = { error: describeError(e) }; },
);
later(settle);
