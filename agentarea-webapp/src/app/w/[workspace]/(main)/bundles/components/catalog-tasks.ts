// The catalog's runnable tasks: every saved task a published bundle ships,
// listed on its own so a person can start that one job. The bundle is what
// installs underneath; the task is what the person came for.
//
// Pure: shared by the explore Server Component and the run dialog.

import type {
  ImportPreview,
  InstallResult,
} from "@/api/client/types.gen";
import {
  agentsWithoutModel,
  existingInstall,
  missingRequiredSetup,
  openIssues,
  type BundleEdit,
} from "./bundle-plan";
import type { CatalogEntry, RawSpec } from "./catalog-data";

/** What one run of a task may cost at most, from its bundle's run budget. */
export type RunCap = { amount: number; currency: string };

export type CatalogTask = {
  /** Unique across the catalog: the bundle's catalog item and the task key. */
  id: string;
  key: string;
  name: string;
  prompt: string;
  agentKey: string;
  /** The agent's name in the bundle, null when the bundle does not name it. */
  agentName: string | null;
  bundleItemId: string;
  bundleTitle: string;
  runCap: RunCap | null;
};

function str(v: unknown): string | null {
  return typeof v === "string" && v ? v : null;
}

function records(v: unknown): Record<string, unknown>[] {
  return Array.isArray(v)
    ? v.filter(
        (x): x is Record<string, unknown> =>
          Boolean(x) && typeof x === "object" && !Array.isArray(x)
      )
    : [];
}

const AMOUNT_KEY = /^amount_([a-z]{3})$/;

/**
 * The run budget that binds a task's agent: the lowest spend cap per run on
 * that agent or on the whole workspace. Null when the bundle sets none.
 */
export function taskRunCap(spec: RawSpec, agentKey: string): RunCap | null {
  let cap: RunCap | null = null;
  for (const p of records(spec.policies)) {
    if (p.target !== "spend" || p.effect !== "cap") continue;
    if (p.enabled === false) continue;
    const subject = str(p.subject) ?? "workspace";
    if (subject !== agentKey && subject !== "workspace") continue;
    const params = (p.params ?? {}) as Record<string, unknown>;
    if (params.period !== "run") continue;
    for (const [k, v] of Object.entries(params)) {
      const m = k.match(AMOUNT_KEY);
      const amount = Number(v);
      if (!m || !Number.isFinite(amount) || amount <= 0) continue;
      if (!cap || amount < cap.amount)
        cap = { amount, currency: m[1].toUpperCase() };
    }
  }
  return cap;
}

/** Every saved task of the catalog's bundles, in the bundles' order. */
export function catalogTasks(bundles: CatalogEntry[]): CatalogTask[] {
  const out: CatalogTask[] = [];
  for (const b of bundles) {
    const agents = new Map(
      records(b.spec.agents).map((a) => [str(a.key), str(a.name)])
    );
    for (const t of records(b.spec.tasks)) {
      const key = str(t.key);
      const agentKey = str(t.agent);
      if (!key || !agentKey) continue;
      out.push({
        id: `${b.id}:${key}`,
        key,
        name: str(t.name) ?? key,
        prompt: str(t.prompt) ?? "",
        agentKey,
        agentName: agents.get(agentKey) ?? null,
        bundleItemId: b.id,
        bundleTitle: b.title,
        runCap: taskRunCap(b.spec, agentKey),
      });
    }
  }
  return out;
}

/** Tasks whose name, text or bundle has every word of `query`. */
export function filterTasks(
  tasks: CatalogTask[],
  query: string
): CatalogTask[] {
  const words = query.toLocaleLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length) return tasks;
  return tasks.filter((t) => {
    const text = [t.name, t.prompt, t.bundleTitle, t.agentName ?? ""]
      .join(" ")
      .toLocaleLowerCase();
    return words.every((w) => text.includes(w));
  });
}

/**
 * Whether the task can start on one click in this workspace.
 *
 * `installed`: its bundle is already in the workspace, so the saved task is
 * there to run. `ready`: the bundle installs as shipped, with nothing to ask —
 * no required setup value, every agent on a model, no blocking finding.
 * `setup`: a person has to fill something in first; `missing` says what.
 */
export type TaskReadiness =
  | { kind: "installed" }
  | { kind: "ready" }
  | { kind: "setup"; missing: string[] };

export function taskReadiness(
  preview: ImportPreview,
  edit: BundleEdit
): TaskReadiness {
  if (existingInstall(preview, edit)) return { kind: "installed" };
  const missing = [
    ...missingRequiredSetup(preview, edit).map((f) => f.label || f.key),
    ...agentsWithoutModel(preview, edit).map((a) => a.name || a.key),
    ...openIssues(preview, edit)
      .filter((i) => i.severity === "block")
      .map((i) => i.message),
  ];
  return missing.length ? { kind: "setup", missing } : { kind: "ready" };
}

/** The saved task an install wrote for the bundle's task `key`. */
export function installedTaskId(
  result: InstallResult,
  key: string
): string | null {
  const e = (result.entities ?? []).find(
    (x) => x.kind === "task" && x.key === key && x.action !== "skipped"
  );
  return e?.id ?? null;
}
