import { describe, expect, it } from "vitest";
import type { ImportPreview, InstallResult } from "@/api/client/types.gen";
import { initialEdit } from "../bundle-plan";
import type { CatalogEntry } from "../catalog-data";
import {
  catalogTasks,
  filterTasks,
  installedTaskId,
  taskReadiness,
  taskRunCap,
} from "../catalog-tasks";

const MODEL = "model-1";
const MODELS = [
  {
    id: MODEL,
    model_name: "default",
    is_active: true,
    managed_by: "platform",
    tags: ["default"],
  },
];

const invoiceSpec = {
  name: "invoice-extraction",
  agents: [{ key: "extractor", name: "Invoice extractor" }],
  tasks: [
    {
      key: "try_demo_invoice",
      name: "Try: extract a demo invoice",
      agent: "extractor",
      prompt: "Extract this demo invoice and draft the journal entry.",
    },
    { key: "broken", name: "No agent" },
  ],
  policies: [
    {
      key: "run_budget",
      subject: "extractor",
      target: "spend",
      effect: "cap",
      params: { amount_usd: "1.00", period: "run" },
    },
    {
      key: "monthly",
      subject: "workspace",
      target: "spend",
      effect: "cap",
      params: { amount_usd: "15.00", period: "month" },
    },
  ],
};

function entry(id: string, title: string, spec: Record<string, unknown>) {
  return { id, title, spec } as unknown as CatalogEntry;
}

describe("catalogTasks", () => {
  it("lists each bundle task with its agent and run cap, skipping a task without an agent", () => {
    const tasks = catalogTasks([
      entry("b1", "Invoice extraction", invoiceSpec),
      entry("b2", "No tasks", { name: "empty" }),
    ]);
    expect(tasks).toHaveLength(1);
    expect(tasks[0]).toMatchObject({
      id: "b1:try_demo_invoice",
      name: "Try: extract a demo invoice",
      agentKey: "extractor",
      agentName: "Invoice extractor",
      bundleTitle: "Invoice extraction",
      runCap: { amount: 1, currency: "USD" },
    });
  });
});

describe("taskRunCap", () => {
  it("takes the lowest per-run spend cap on the agent or the workspace", () => {
    const spec = {
      policies: [
        ...invoiceSpec.policies,
        {
          target: "spend",
          effect: "cap",
          subject: "workspace",
          params: { amount_eur: 0.5, period: "run" },
        },
      ],
    };
    expect(taskRunCap(spec, "extractor")).toEqual({
      amount: 0.5,
      currency: "EUR",
    });
  });

  it("ignores a month budget, another agent's cap and a disabled one", () => {
    const spec = {
      policies: [
        invoiceSpec.policies[1],
        { ...invoiceSpec.policies[0], subject: "other" },
        { ...invoiceSpec.policies[0], enabled: false },
      ],
    };
    expect(taskRunCap(spec, "extractor")).toBeNull();
  });
});

describe("filterTasks", () => {
  const tasks = catalogTasks([entry("b1", "Invoice extraction", invoiceSpec)]);
  it("matches every word across name, text and bundle", () => {
    expect(filterTasks(tasks, "invoice journal")).toHaveLength(1);
    expect(filterTasks(tasks, "invoice tender")).toHaveLength(0);
    expect(filterTasks(tasks, "  ")).toHaveLength(1);
  });
});

function preview(over: Partial<ImportPreview> = {}): ImportPreview {
  return {
    installable: true,
    setup: [],
    issues: [],
    bundle: {
      name: "invoice-extraction",
      agents: [{ key: "extractor", name: "Invoice extractor" }],
    } as ImportPreview["bundle"],
    ...over,
  };
}

describe("taskReadiness", () => {
  it("is ready when nothing has to be asked", () => {
    const p = preview();
    expect(taskReadiness(p, initialEdit(p, MODELS))).toEqual({
      kind: "ready",
    });
  });

  it("is installed when the bundle's name is already taken by an install", () => {
    const p = preview({
      installable: false,
      issues: [{ severity: "block", message: "exists", code: "bundle_exists" }],
      existing_install: {
        id: "inst-1",
        name: "invoice-extraction",
        created_by: "u",
        updated_at: "2026-12-20T00:00:00Z",
      },
    });
    expect(taskReadiness(p, initialEdit(p, MODELS))).toEqual({
      kind: "installed",
    });
  });

  it("asks for setup when a required value, a model or a blocking finding is missing", () => {
    const p = preview({
      setup: [
        { key: "token", label: "Bot token", type: "secret", required: true },
      ],
      issues: [
        { severity: "block", message: "unknown toolset(s): x" },
        {
          severity: "block",
          message:
            "agent 'extractor': model needs setup field(s) model, which have no value",
          entity_key: "extractor",
        },
      ],
    });
    expect(taskReadiness(p, initialEdit(p, []))).toEqual({
      kind: "setup",
      missing: [
        { kind: "setup", label: "Bot token" },
        { kind: "model", agent: "Invoice extractor" },
        { kind: "issue", message: "unknown toolset(s): x" },
      ],
    });
  });
});

describe("installedTaskId", () => {
  it("finds the saved task the install wrote for the key", () => {
    const result: InstallResult = {
      bundle_name: "invoice-extraction",
      entities: [
        {
          kind: "agent",
          key: "extractor",
          name: "x",
          action: "created",
          id: "a1",
        },
        {
          kind: "task",
          key: "try_demo_invoice",
          name: "t",
          action: "created",
          id: "t1",
        },
        { kind: "task", key: "skipped", name: "s", action: "skipped" },
      ],
    };
    expect(installedTaskId(result, "try_demo_invoice")).toBe("t1");
    expect(installedTaskId(result, "skipped")).toBeNull();
    expect(installedTaskId(result, "missing")).toBeNull();
  });
});
