import { z } from "zod";

const zName = z.string().min(1).max(255);

/** Connection name to the read-only tools of it the page calls. */
export const zPageReads = z
  .record(zName, z.array(zName).min(1).max(20))
  .refine((reads) => Object.keys(reads).length <= 10, "At most 10 connections");

/** What a page asks of connections: which reads, and which connection a name is. */
export const zPageAsks = z.object({
  reads: zPageReads,
  /** Name in `reads` to the connection's own name or id; the name itself when left out. */
  connections: z.record(zName, zName).optional(),
});

const zPageNeeds = zPageAsks.strict().extend({
  /** Connection name to why the page reads it, in its author's words. */
  why: z.record(zName, z.string().max(1000)).optional(),
});

/**
 * The name a page declares to read the workspace itself: its runs, saved tasks,
 * streams and inbox. A connection of the same name goes by its id.
 */
export const WORKSPACE_SOURCE = "agentarea";

/** What a page declares it needs; it gets nothing it did not declare. */
export type PageNeeds = z.infer<typeof zPageNeeds>;

/** A connection a page declared, as the viewer reaches it. */
export type PageConnection = {
  /** The name in the page's declaration. */
  declared: string;
  id: string;
  name: string;
  /** The read-only tools of it that the page declared. */
  tools: string[];
};

// Each scan below goes over the page once: it runs in the app's own tab, and a
// page may be made to be slow to read.
function declaration(html: string): string | null {
  const script = /<script(?=[\s>])/gi;
  while (script.exec(html)) {
    const end = html.indexOf(">", script.lastIndex);
    if (end < 0) return null;
    const attributes = html.slice(script.lastIndex, end);
    script.lastIndex = end + 1;
    if (
      attributes.length > 200 ||
      !/\sid\s*=\s*(?:"agentarea"|'agentarea'|agentarea(?=\s|$))/i.test(
        attributes
      )
    ) {
      continue;
    }
    const close = /<\/script/gi;
    close.lastIndex = end + 1;
    const closed = close.exec(html);
    return closed ? html.slice(end + 1, closed.index) : null;
  }
  return null;
}

/**
 * The page's declaration, `<script type="application/json" id="agentarea">`,
 * or null for a page without one: it is shown as it is. Throws on a
 * declaration that cannot be read.
 */
export function pageNeeds(html: string): PageNeeds | null {
  const found = declaration(html);
  if (found === null) return null;
  let declared: unknown;
  try {
    declared = JSON.parse(found);
  } catch (error) {
    throw new Error(`not JSON (${String(error)})`);
  }
  const needs = zPageNeeds.safeParse(declared);
  if (!needs.success) {
    throw new Error(
      needs.error.issues
        .map((issue) =>
          [issue.path.join("."), issue.message].filter(Boolean).join(": ")
        )
        .join("; ")
    );
  }
  return needs.data;
}

export const zPageRead = z.object({
  connector: zName,
  tool: zName,
  args: z.record(z.string(), z.unknown()),
});

/** One read a page asks for. */
export type PageRead = z.infer<typeof zPageRead>;

// One opening of the page: an answer to an earlier one is not for this.
const zSession = z.string().min(1).max(64);

const zPageMessage = z.discriminatedUnion("method", [
  z.object({ method: z.literal("agentarea/open"), session: zSession }),
  zPageRead.extend({
    method: z.literal("agentarea/read"),
    session: zSession,
    id: z.number().int(),
  }),
  z.object({
    method: z.literal("agentarea/link"),
    session: zSession,
    href: z.string().max(4096),
    /** Asked for with the modifier key or the middle button. */
    newTab: z.boolean(),
  }),
]);

/** What a page says to the viewer around it. */
export type PageMessage = z.infer<typeof zPageMessage>;

/** What the page sent, or null for any other message. */
export function pageMessage(message: unknown): PageMessage | null {
  const parsed = zPageMessage.safeParse(message);
  return parsed.success ? parsed.data : null;
}

export type PageAnswer =
  | { ok: true; data: unknown }
  | { ok: false; error: string };

const zCalled = z.object({
  connector: z.string().optional(),
  content: z
    .array(z.object({ type: z.string(), text: z.string().optional() }).loose())
    .optional(),
  structuredContent: z.unknown().optional(),
  is_error: z.boolean().optional(),
  action_required: z.unknown().optional(),
});

// A connection's answer is cut to 64 KB with this at its end; half a list must
// not pass for a list.
const CUT = /\.\.\.\[truncated, original (\d+) bytes\]$/;

/** What tools_call_read answered, as the page reads it. */
export function pageAnswer(text: string, isError: boolean): PageAnswer {
  if (isError) return { ok: false, error: text };
  let result: unknown;
  try {
    result = JSON.parse(text);
  } catch {
    return { ok: false, error: "Unexpected answer" };
  }
  const called = zCalled.safeParse(result);
  if (!called.success) return { ok: false, error: "Unexpected answer" };
  const {
    content = [],
    structuredContent,
    is_error,
    action_required,
    connector,
  } = called.data;
  if (action_required) {
    return { ok: false, error: `Sign in to ${connector ?? "the app"} first` };
  }
  const said = content.map((block) => block.text ?? "").join("\n");
  if (is_error) return { ok: false, error: said };
  if (structuredContent !== undefined && structuredContent !== null) {
    return { ok: true, data: structuredContent };
  }
  const cut = CUT.exec(said);
  if (cut) {
    return {
      ok: false,
      error: `The answer is ${Math.ceil(Number(cut[1]) / 1024)} KB, over the 64 KB a page can read at once: ask for fewer rows`,
    };
  }
  try {
    return { ok: true, data: JSON.parse(said) };
  } catch {
    return { ok: true, data: said };
  }
}
