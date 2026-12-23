import { z } from "zod";

/** The tool a browser server offers for a person to look at it and drive it. */
export const BROWSER_VIEW_TOOL = "browser_view";

const point = { x: z.number(), y: z.number() };

/** What a person does in the task's browser. */
export const zBrowserAction = z.discriminatedUnion("type", [
  z.object({ type: z.literal("click"), ...point }),
  z.object({ type: z.literal("scroll"), ...point, dy: z.number() }),
  z.object({ type: z.literal("text"), text: z.string().max(10_000) }),
  z.object({ type: z.literal("key"), key: z.string().max(64) }),
  z.object({ type: z.literal("open"), url: z.string().max(8_192) }),
  z.object({ type: z.literal("new"), url: z.string().max(8_192) }),
  z.object({ type: z.literal("close"), pageId: z.string().max(128) }),
  z.object({ type: z.literal("keep") }),
  z.object({ type: z.literal("back") }),
  z.object({ type: z.literal("forward") }),
  z.object({ type: z.literal("reload") }),
  z.object({ type: z.literal("select"), pageId: z.string().max(128) }),
]);

export type BrowserAction = z.infer<typeof zBrowserAction>;

const zActionSchema = z.object({
  properties: z.object({
    action: z.object({
      properties: z.object({ type: z.object({ enum: z.array(z.string()) }) }),
    }),
  }),
});

/** The actions a server's browser tool takes: an older one lacks some. */
export function browserActions(inputSchema: unknown): string[] {
  const schema = zActionSchema.safeParse(inputSchema);
  return schema.success
    ? schema.data.properties.action.properties.type.enum
    : [];
}

/** What the server says of the browser beside its picture. */
export const zBrowserState = z.object({
  open: z.boolean(),
  url: z.string().optional(),
  error: z.string().optional(),
  /** After `keep`: whether there was a login to keep. */
  kept: z.boolean().optional(),
  pages: z.array(
    z.object({
      pageId: z.string(),
      title: z.string(),
      url: z.string(),
      isActive: z.boolean(),
    })
  ),
});

export type BrowserFrame = z.infer<typeof zBrowserState> & {
  /** The page as a data URL; absent while no page is open. */
  image?: string;
};

const MODIFIER_KEYS = new Set(["Shift", "Control", "Alt", "Meta", "AltGraph"]);

/**
 * The action a key press stands for, or null for one the page does not get:
 * a bare modifier, a dead key, and paste, whose text comes with its own event.
 */
export function keyAction(event: {
  key: string;
  ctrlKey: boolean;
  metaKey: boolean;
  altKey: boolean;
  shiftKey: boolean;
}): BrowserAction | null {
  const { key } = event;
  if (MODIFIER_KEYS.has(key) || key === "Dead" || key === "Process") {
    return null;
  }
  // The browser runs on Linux: Command there is Control.
  const command = event.ctrlKey || event.metaKey;
  if (command && key.toLowerCase() === "v") return null;
  if (key.length === 1 && !command) return { type: "text", text: key };
  const held = [
    command && "Control",
    event.altKey && "Alt",
    event.shiftKey && "Shift",
  ].filter(Boolean);
  return { type: "key", key: [...held, key].join("+") };
}

/**
 * Takes the next action off the queue, with the ones right behind it that make
 * one with it: letters typed in a row, turns of the wheel.
 */
export function takeAction(queue: BrowserAction[]): BrowserAction | undefined {
  let action = queue.shift();
  for (let next = queue[0]; action && next; next = queue[0]) {
    if (action.type === "text" && next.type === "text") {
      action = { type: "text", text: action.text + next.text };
    } else if (action.type === "scroll" && next.type === "scroll") {
      action = { ...next, dy: action.dy + next.dy };
    } else {
      break;
    }
    queue.shift();
  }
  return action;
}
