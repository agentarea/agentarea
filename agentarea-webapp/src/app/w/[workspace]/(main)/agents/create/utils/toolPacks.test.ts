import { describe, expect, it } from "vitest";
import type { BuiltinToolConfig } from "../types";
import {
  hasMethod,
  isCustomSet,
  pickedCount,
  searchPacks,
  startingTools,
  toolPacks,
  withMethod,
  withToolsets,
  type Toolset,
} from "./toolPacks";

const toolset = (
  name: string,
  group: Toolset["group"],
  ...methods: string[]
): Toolset => ({
  name,
  group,
  available_methods: methods.map((method) => ({
    name: method,
    display_name: method,
    description: "",
  })),
});

const files = toolset("agentarea/files", "sandbox", "list_files", "save_file");
const shell = toolset("agentarea/shell", "sandbox", "bash");
const library = toolset("agentarea/context", "library", "list_org_files");
const web = toolset("agentarea/web", "web", "fetch_webpage", "search_web");
const secrets = toolset("agentarea/secrets", "access", "list", "create");
const llm = toolset("agentarea/llm", null, "call");
const catalogue = [files, shell, library, web, secrets, llm];

const names = (tools: BuiltinToolConfig[]) => tools.map((t) => t.tool_name);

describe("toolPacks", () => {
  it("groups the catalogue in the form's order", () => {
    expect(toolPacks(catalogue, []).map((pack) => pack.id)).toEqual([
      "sandbox",
      "web",
      "library",
      "access",
    ]);
  });

  it("shows a toolset in no group only where the agent has it", () => {
    const packs = toolPacks(catalogue, [{ tool_name: llm.name }]);
    expect(packs.at(-1)).toEqual({ id: "other", toolsets: [llm] });
  });
});

describe("startingTools", () => {
  it("gives files, internet and company files, and no access tools", () => {
    expect(names(startingTools(catalogue))).toEqual([
      files.name,
      shell.name,
      web.name,
      library.name,
    ]);
  });
});

describe("withToolsets", () => {
  it("turns the whole pack on, keeping an entry's own settings", () => {
    const media = toolset("agentarea/media", "media", "image", "video");
    const next = withToolsets(
      [
        {
          tool_name: media.name,
          image_model_id: "m1",
          requires_user_confirmation: true,
          disabled_methods: { video: false },
        },
      ],
      [media],
      true
    );
    expect(next).toEqual([
      {
        tool_name: media.name,
        image_model_id: "m1",
        requires_user_confirmation: true,
        disabled_methods: undefined,
      },
    ]);
  });

  it("turns a pack off and leaves entries the catalogue does not know", () => {
    const selected = withToolsets(
      [{ tool_name: "vendor/custom" }],
      [files, shell],
      true
    );
    expect(names(withToolsets(selected, [files, shell], false))).toEqual([
      "vendor/custom",
    ]);
  });
});

describe("withMethod", () => {
  it("gives a single tool out of a toolset the agent did not have", () => {
    const selected = withMethod([], web, "search_web", true);
    expect(selected).toEqual([
      { tool_name: web.name, disabled_methods: { fetch_webpage: false } },
    ]);
    expect(hasMethod(selected, web, "search_web")).toBe(true);
    expect(hasMethod(selected, web, "fetch_webpage")).toBe(false);
    expect(pickedCount(selected, [web])).toEqual({ picked: 1, total: 2 });
    expect(isCustomSet(selected, toolPacks(catalogue, selected))).toBe(true);
  });

  it("is a whole pack again once every tool is ticked", () => {
    const one = withMethod([], web, "search_web", true);
    const all = withMethod(one, web, "fetch_webpage", true);
    expect(all).toEqual([{ tool_name: web.name, disabled_methods: undefined }]);
    expect(isCustomSet(all, toolPacks(catalogue, all))).toBe(false);
  });

  it("drops the toolset with its last tool", () => {
    const one = withMethod([], web, "search_web", true);
    expect(withMethod(one, web, "search_web", false)).toEqual([]);
  });
});

describe("isCustomSet", () => {
  it("counts a pack with one of its toolsets missing", () => {
    const selected = [{ tool_name: shell.name }];
    expect(isCustomSet(selected, toolPacks(catalogue, selected))).toBe(true);
  });
});

describe("searchPacks", () => {
  const label = {
    pack: (id: string) => (id === "web" ? "Интернет" : id),
    toolset: (t: Toolset) => t.name,
    method: (_: Toolset, method: string) => method,
  };
  const packs = toolPacks(catalogue, []);

  const shown = (query: string) =>
    searchPacks(packs, query, label).map(({ pack, toolsets }) => [
      pack.id,
      ...toolsets.flatMap(({ methods }) => methods),
    ]);

  it("lists everything without a query", () => {
    expect(shown("").map(([id]) => id)).toEqual(packs.map((pack) => pack.id));
  });

  it("lists a pack whole when its own name matches", () => {
    expect(shown("интер")).toEqual([["web", "fetch_webpage", "search_web"]]);
  });

  it("lists only the tools that match, over whole toolsets", () => {
    expect(shown("save")).toEqual([["sandbox", "save_file"]]);
    // Ticking a found tool must not turn on the ones the search hides.
    const [{ toolsets }] = searchPacks(packs, "save", label);
    const selected = withMethod([], toolsets[0].toolset, "save_file", true);
    expect(hasMethod(selected, files, "list_files")).toBe(false);
  });
});
