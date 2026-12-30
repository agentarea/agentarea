import type { ToolMethodResponse, ToolResponse } from "@/api/client/types.gen";
import type { BuiltinToolConfig } from "../types";

export type ToolPackId = NonNullable<ToolResponse["group"]>;

/** A code toolset of the catalogue, as `GET /v1/agents/tools` lists it. */
export type Toolset = Pick<ToolResponse, "name"> & {
  display_name?: string;
  group?: ToolPackId | null;
  available_methods?: Pick<
    ToolMethodResponse,
    "name" | "display_name" | "description"
  >[];
};

/** Toolsets switched on together; `other` holds the ones in no group. */
export type ToolPack = { id: ToolPackId | "other"; toolsets: Toolset[] };

/** The order the form lists the packs in, everyday ones first. */
const PACK_ORDER: ToolPack["id"][] = [
  "sandbox",
  "web",
  "library",
  "media",
  "tasks",
  "platform",
  "access",
  "other",
];

/** What a new agent starts with, before anyone picks anything. */
const STARTING_PACKS: ToolPack["id"][] = ["sandbox", "web", "library"];

/**
 * The catalogue as packs. A toolset in no group cannot be set up in the form,
 * so it is shown only where the agent already has it.
 */
export function toolPacks(
  catalogue: Toolset[],
  selected: BuiltinToolConfig[]
): ToolPack[] {
  return PACK_ORDER.map((id) => ({
    id,
    toolsets: catalogue.filter((toolset) =>
      id === "other"
        ? !toolset.group &&
          selected.some((entry) => entry.tool_name === toolset.name)
        : toolset.group === id
    ),
  })).filter((pack) => pack.toolsets.length > 0);
}

const entryOf = (selected: BuiltinToolConfig[], toolset: Toolset) =>
  selected.find((entry) => entry.tool_name === toolset.name);

const methodNames = (toolset: Toolset) =>
  (toolset.available_methods ?? []).map((method) => method.name);

export function hasMethod(
  selected: BuiltinToolConfig[],
  toolset: Toolset,
  method: string
): boolean {
  const entry = entryOf(selected, toolset);
  return Boolean(entry) && !(method in (entry?.disabled_methods ?? {}));
}

/** How many of the toolsets' tools the agent has. */
export function pickedCount(
  selected: BuiltinToolConfig[],
  toolsets: Toolset[]
): { picked: number; total: number } {
  let picked = 0;
  let total = 0;
  for (const toolset of toolsets) {
    for (const method of methodNames(toolset)) {
      total += 1;
      if (hasMethod(selected, toolset, method)) picked += 1;
    }
  }
  return { picked, total };
}

/** Whether some pack is only part on, which the pack switches cannot say. */
export function isCustomSet(
  selected: BuiltinToolConfig[],
  packs: ToolPack[]
): boolean {
  return packs.some(({ toolsets }) => {
    const { picked, total } = pickedCount(selected, toolsets);
    return picked > 0 && picked < total;
  });
}

/** Every tool of the toolsets on, or all of them off; other entries stay. */
export function withToolsets(
  selected: BuiltinToolConfig[],
  toolsets: Toolset[],
  on: boolean
): BuiltinToolConfig[] {
  const names = new Set(toolsets.map((toolset) => toolset.name));
  if (!on) return selected.filter((entry) => !names.has(entry.tool_name));
  const kept = selected.map((entry) =>
    names.has(entry.tool_name)
      ? { ...entry, disabled_methods: undefined }
      : entry
  );
  const missing = toolsets.filter((toolset) => !entryOf(selected, toolset));
  return [...kept, ...missing.map(({ name }) => ({ tool_name: name }))];
}

/** One tool on or off; a toolset left without tools leaves the agent. */
export function withMethod(
  selected: BuiltinToolConfig[],
  toolset: Toolset,
  method: string,
  on: boolean
): BuiltinToolConfig[] {
  const off = methodNames(toolset).filter((name) =>
    name === method ? !on : !hasMethod(selected, toolset, name)
  );
  if (off.length === methodNames(toolset).length) {
    return withToolsets(selected, [toolset], false);
  }
  const disabled_methods = off.length
    ? Object.fromEntries(off.map((name) => [name, false]))
    : undefined;
  if (!entryOf(selected, toolset)) {
    return [...selected, { tool_name: toolset.name, disabled_methods }];
  }
  return selected.map((entry) =>
    entry.tool_name === toolset.name ? { ...entry, disabled_methods } : entry
  );
}

export function startingTools(catalogue: Toolset[]): BuiltinToolConfig[] {
  return withToolsets(
    [],
    toolPacks(catalogue, [])
      .filter((pack) => STARTING_PACKS.includes(pack.id))
      .flatMap((pack) => pack.toolsets),
    true
  );
}

/** A pack as a search shows it: the toolsets are whole, `methods` is what to list. */
export type FoundPack = {
  pack: ToolPack;
  toolsets: { toolset: Toolset; methods: string[] }[];
};

/**
 * What a search shows of the packs: a pack or a toolset found by its own name
 * lists all its tools, otherwise only the tools that match.
 */
export function searchPacks(
  packs: ToolPack[],
  query: string,
  label: {
    pack: (id: ToolPack["id"]) => string;
    toolset: (toolset: Toolset) => string;
    method: (toolset: Toolset, method: string) => string;
  }
): FoundPack[] {
  const needle = query.trim().toLowerCase();
  const matches = (text: string) => text.toLowerCase().includes(needle);
  return packs.flatMap((pack) => {
    const wholePack = matches(label.pack(pack.id));
    const toolsets = pack.toolsets.flatMap((toolset) => {
      const whole = wholePack || matches(label.toolset(toolset));
      const methods = methodNames(toolset).filter(
        (method) => whole || matches(label.method(toolset, method))
      );
      return methods.length ? [{ toolset, methods }] : [];
    });
    return toolsets.length ? [{ pack, toolsets }] : [];
  });
}
