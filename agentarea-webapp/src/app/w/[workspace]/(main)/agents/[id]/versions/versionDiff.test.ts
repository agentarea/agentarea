import { describe, expect, it } from "vitest";
import type { AgentVersionDetail } from "@/api/client/types.gen";
import { diffLines, diffVersions } from "./versionDiff";

const version = (over: Partial<AgentVersionDetail>): AgentVersionDetail => ({
  number: 1,
  current: false,
  origin: "edit",
  changes: [],
  created_by: "u1",
  created_at: "2026-12-22T10:00:00Z",
  agent_type: "stateless",
  planning: false,
  a2ui_enabled: false,
  tools: [],
  skills: [],
  missing: [],
  ...over,
});

describe("diffLines", () => {
  it("keeps a changed line in its context and folds the rest", () => {
    const before = Array.from({ length: 12 }, (_, i) => `line ${i}`);
    const after = before.with(6, "new");
    expect(diffLines(before.join("\n"), after.join("\n"))).toEqual([
      { type: "gap", count: 3 },
      { type: "same", text: "line 3" },
      { type: "same", text: "line 4" },
      { type: "same", text: "line 5" },
      { type: "removed", text: "line 6" },
      { type: "added", text: "new" },
      { type: "same", text: "line 7" },
      { type: "same", text: "line 8" },
      { type: "same", text: "line 9" },
      { type: "gap", count: 2 },
    ]);
  });

  it("reads an empty text as no lines", () => {
    expect(diffLines("", "a\nb")).toEqual([
      { type: "added", text: "a" },
      { type: "added", text: "b" },
    ]);
  });
});

describe("diffVersions", () => {
  it("finds nothing between a version and itself", () => {
    const v = version({ instruction: "x", model_id: "m" });
    expect(diffVersions(v, v)).toEqual([]);
  });

  it("tells a tool's setup from its approval, and a skill's version from the skill", () => {
    const before = version({
      model_id: "m1",
      tools: [
        { type: "code", name: "agentarea/web" },
        {
          type: "connection",
          name: "crm",
          settings: { allowed_tools: [{ tool_name: "read" }] },
        },
      ],
      skills: [{ id: "s", name: "PDF", version_id: "v1" }],
    });
    const after = version({
      model_id: "m2",
      tools: [
        {
          type: "code",
          name: "agentarea/web",
          settings: { requires_user_confirmation: true },
        },
        {
          type: "connection",
          name: "crm",
          settings: {
            allowed_tools: [{ tool_name: "read" }, { tool_name: "send" }],
          },
        },
      ],
      skills: [{ id: "s", name: "PDF", version_id: "v2" }],
      planning: true,
    });
    expect(diffVersions(before, after)).toEqual([
      {
        field: "model",
        removed: [{ kind: "model", id: "m1" }],
        added: [{ kind: "model", id: "m2" }],
        changed: [],
      },
      {
        field: "tools",
        removed: [],
        added: [],
        changed: [{ kind: "connection", id: "crm" }],
      },
      {
        field: "approvals",
        removed: [],
        added: [{ kind: "tool", id: "agentarea/web" }],
        changed: [],
      },
      {
        field: "skills",
        removed: [],
        added: [],
        changed: [{ kind: "skill", id: "s", name: "PDF" }],
      },
      {
        field: "behaviour",
        removed: [],
        added: [{ kind: "behaviour", id: "planning" }],
        changed: [],
      },
    ]);
  });
});
