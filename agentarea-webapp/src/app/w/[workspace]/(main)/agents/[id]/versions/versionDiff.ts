import type { AgentVersionDetail } from "@/api/client/types.gen";

export type ChangedField = AgentVersionDetail["changes"][number];

/** A thing a version has: `id` tells it apart, `name` is what the version calls it. */
export type VersionItem = {
  kind:
    | AgentVersionDetail["missing"][number]["kind"]
    | "reasoning"
    | "behaviour";
  id: string;
  name?: string;
};

export type DiffLine =
  | { type: "same" | "added" | "removed"; text: string }
  | { type: "gap"; count: number };

export type VersionChange =
  | { field: "instruction"; lines: DiffLine[] }
  | {
      field: Exclude<ChangedField, "instruction">;
      removed: VersionItem[];
      added: VersionItem[];
      /** There before and after, set up differently. */
      changed: VersionItem[];
    };

type Tool = AgentVersionDetail["tools"][number];

/** Unchanged lines kept around a change, so it reads in place. */
const CONTEXT = 3;

function rawLineDiff(before: string[], after: string[]) {
  // lengths[i][j]: the longest common run of lines of before[i..] and after[j..].
  const lengths = Array.from({ length: before.length + 1 }, () =>
    new Array<number>(after.length + 1).fill(0)
  );
  for (let i = before.length - 1; i >= 0; i--) {
    for (let j = after.length - 1; j >= 0; j--) {
      lengths[i][j] =
        before[i] === after[j]
          ? lengths[i + 1][j + 1] + 1
          : Math.max(lengths[i + 1][j], lengths[i][j + 1]);
    }
  }
  const out: Exclude<DiffLine, { type: "gap" }>[] = [];
  let i = 0;
  let j = 0;
  while (i < before.length || j < after.length) {
    if (i < before.length && j < after.length && before[i] === after[j]) {
      out.push({ type: "same", text: before[i] });
      i++;
      j++;
    } else if (
      j >= after.length ||
      (i < before.length && lengths[i + 1][j] >= lengths[i][j + 1])
    ) {
      out.push({ type: "removed", text: before[i++] });
    } else {
      out.push({ type: "added", text: after[j++] });
    }
  }
  return out;
}

/** Line by line what turns `before` into `after`; long unchanged runs are gaps. */
export function diffLines(before: string, after: string): DiffLine[] {
  const split = (text: string) => (text === "" ? [] : text.split("\n"));
  const lines = rawLineDiff(split(before), split(after));
  const near = lines.map(() => false);
  lines.forEach((line, at) => {
    if (line.type === "same") return;
    const end = Math.min(lines.length - 1, at + CONTEXT);
    for (let k = Math.max(0, at - CONTEXT); k <= end; k++) near[k] = true;
  });
  const out: DiffLine[] = [];
  lines.forEach((line, at) => {
    if (near[at]) {
      out.push(line);
      return;
    }
    const last = out.at(-1);
    if (last?.type === "gap") last.count++;
    else out.push({ type: "gap", count: 1 });
  });
  return out;
}

function toolItem(tool: Tool): VersionItem {
  switch (tool.type) {
    case "connection":
      return { kind: "connection", id: tool.name };
    case "agent":
      return {
        kind: "agent",
        id: tool.settings?.agent_id || tool.name,
        name: tool.name,
      };
    case "task":
      return {
        kind: "tool",
        id: tool.settings.task_definition_id,
        name: tool.name,
      };
    default:
      return { kind: "tool", id: tool.name };
  }
}

/** What of a tool's settings is its setup: approvals are listed on their own. */
function toolSetup(tool: Tool): string {
  const clean = (value: unknown): unknown => {
    if (Array.isArray(value)) return value.map(clean);
    if (value === null || typeof value !== "object") return value;
    return Object.fromEntries(
      Object.entries(value)
        .filter(([key, v]) => v != null && key !== "requires_user_confirmation")
        .sort(([a], [b]) => a.localeCompare(b))
        .map(([key, v]) => [key, clean(v)])
    );
  };
  return JSON.stringify(clean(tool.settings ?? {}));
}

/** The tools a person has to approve: a whole entry, or one tool of a connection. */
function heldTools(version: AgentVersionDetail): VersionItem[] {
  return version.tools.flatMap((tool) => {
    const item = toolItem(tool);
    const held: VersionItem[] = tool.settings?.requires_user_confirmation
      ? [item]
      : [];
    if (tool.type === "connection") {
      for (const allowed of tool.settings?.allowed_tools ?? []) {
        if (!allowed.requires_user_confirmation) continue;
        held.push({
          kind: "tool",
          id: `${tool.name}:${allowed.tool_name}`,
          name: allowed.tool_name,
        });
      }
    }
    return held;
  });
}

function behaviours(version: AgentVersionDetail): VersionItem[] {
  const ids = [`type:${version.agent_type}`];
  if (version.planning) ids.push("planning");
  if (version.a2ui_enabled) ids.push("a2ui");
  if (version.answer_check?.enabled) ids.push("answerCheck");
  return ids.map((id) => ({ kind: "behaviour", id }));
}

function reasoning(version: AgentVersionDetail): VersionItem[] {
  const value = version.reasoning_effort || version.reasoning_max_tokens;
  return value
    ? [{ kind: "reasoning", id: String(value), name: String(value) }]
    : [];
}

function models(version: AgentVersionDetail): VersionItem[] {
  const out: VersionItem[] = [];
  if (version.model_id) out.push({ kind: "model", id: version.model_id });
  if (version.client_id) out.push({ kind: "client", id: version.client_id });
  return out;
}

const key = (item: VersionItem) => `${item.kind}:${item.id}`;

function compare(
  before: VersionItem[],
  after: VersionItem[],
  differs: (key: string) => boolean = () => false
) {
  const had = new Set(before.map(key));
  const has = new Set(after.map(key));
  return {
    removed: before.filter((item) => !has.has(key(item))),
    added: after.filter((item) => !had.has(key(item))),
    changed: after.filter((item) => had.has(key(item)) && differs(key(item))),
  };
}

/** Everything that differs between two versions, in the order the editor shows it. */
export function diffVersions(
  before: AgentVersionDetail,
  after: AgentVersionDetail
): VersionChange[] {
  const out: VersionChange[] = [];
  const was = before.instruction ?? "";
  const is = after.instruction ?? "";
  if (was !== is) {
    out.push({ field: "instruction", lines: diffLines(was, is) });
  }
  const setups = (version: AgentVersionDetail) =>
    new Map(
      version.tools.map((tool) => [key(toolItem(tool)), toolSetup(tool)])
    );
  const skills = (version: AgentVersionDetail) =>
    new Map(version.skills.map((skill) => [`skill:${skill.id}`, skill]));
  const [oldSetups, newSetups] = [setups(before), setups(after)];
  const [oldSkills, newSkills] = [skills(before), skills(after)];
  const skillItems = (version: AgentVersionDetail): VersionItem[] =>
    version.skills.map(({ id, name }) => ({ kind: "skill", id, name }));

  const add = (
    field: Exclude<ChangedField, "instruction">,
    change: ReturnType<typeof compare>
  ) => {
    if (change.added.length || change.removed.length || change.changed.length) {
      out.push({ field, ...change });
    }
  };
  add("model", compare(models(before), models(after)));
  add("reasoning", compare(reasoning(before), reasoning(after)));
  add(
    "tools",
    compare(
      before.tools.map(toolItem),
      after.tools.map(toolItem),
      (k) => oldSetups.get(k) !== newSetups.get(k)
    )
  );
  add("approvals", compare(heldTools(before), heldTools(after)));
  add(
    "skills",
    compare(
      skillItems(before),
      skillItems(after),
      (k) => oldSkills.get(k)?.version_id !== newSkills.get(k)?.version_id
    )
  );
  const checks = [before.answer_check, after.answer_check].map((check) =>
    JSON.stringify(check ?? null)
  );
  add(
    "behaviour",
    compare(
      behaviours(before),
      behaviours(after),
      (k) => k === "behaviour:answerCheck" && checks[0] !== checks[1]
    )
  );
  return out;
}
