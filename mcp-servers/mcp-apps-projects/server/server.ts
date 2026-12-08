import { registerAppResource, registerAppTool, RESOURCE_MIME_TYPE } from "@modelcontextprotocol/ext-apps/server";
import type { AppStore } from "@kit/store/store.ts";
import { McpServer, type ReadResourceResult } from "@modelcontextprotocol/server";
import fs from "node:fs/promises";
import path from "node:path";
import { z } from "zod";
import { assess, todayIn, type Snapshot } from "../shared/health.ts";
import { COLLECTION_NAMES, COLLECTIONS, projectSchema, type Collection, type Project } from "../shared/model.ts";
import { findItem, labelOf, TABS, TraceIndex } from "../shared/trace.ts";
import { readProject, writeProject } from "./db.ts";

export const HEALTH_URI = "ui://projects/health.html";
export const VIEW_FILES = ["health.html"];

const EMPTY: Project = projectSchema.parse({ name: "No project yet" });

function snapshotOf(stored: { project: Project; updatedAt: string } | null, tab: string | null): Snapshot {
  const project = stored?.project ?? EMPTY;
  return {
    empty: stored === null,
    project,
    health: assess(project, todayIn(project.timezone)),
    updatedAt: stored?.updatedAt ?? null,
    tab,
  };
}

/** What a model reads next to the board: the color, why, and what to look at. */
export function summarize(snapshot: Snapshot): string {
  if (snapshot.empty) {
    return "No project is loaded yet. Call load_project with the plan, meetings, artifacts, stakeholders, problems, requirements and RAID log.";
  }
  const { project, health } = snapshot;
  const m = health.metrics;
  const lines = [
    `${project.name}${project.client ? ` (${project.client})` : ""}: overall ${health.rag.toUpperCase()} as of ${health.today}.`,
    `Streams: ${health.streams.map((s) => `${s.key} ${s.rag}`).join(", ")}.`,
    `Meetings ${m.meetings.held}/${m.meetings.total} held (${m.meetings.documented} documented, ${m.meetings.unconfirmed} past but unconfirmed, ${m.meetings.upcoming} upcoming).`,
    `Client inputs ${m.inputs.received}/${m.inputs.total} received, ${m.inputs.partial} partial, ${m.inputs.overdue} overdue.`,
    `Deliverables ${m.deliverables.accepted}/${m.deliverables.total} accepted, ${m.deliverables.overdue} overdue.`,
    `Problems ${m.problems.open} open (${m.problems.critical} critical, ${m.problems.high} high; ${m.problems.withoutRequirement} with no requirement yet). Requirements ${m.requirements.total} (${m.requirements.agreed} agreed, ${m.requirements.disputed} disputed).`,
    `RAID: ${m.raid.risks} open risks/issues, ${m.raid.decisions} decisions and ${m.raid.questions} questions pending, ${m.raid.contradictions} contradictions, ${m.raid.overdue} overdue.`,
  ];
  if (m.nextMilestone) lines.push(`Next milestone: ${m.nextMilestone.name} on ${m.nextMilestone.date} (in ${m.nextMilestone.inDays} days).`);
  if (project.health?.note) lines.push(`Lead's note: ${project.health.note}`);
  lines.push("The board is shown to the user. Use trace_item to follow one item's links.");
  return lines.join("\n");
}

const looseItem = z.looseObject({ id: z.string().min(1) });
const collectionPatch = (describe: string) =>
  z
    .object(Object.fromEntries(COLLECTION_NAMES.map((name) => [name, z.array(describe === "items" ? looseItem : z.string()).optional()])))
    .partial();

/**
 * The app is one view and its tools over the instance's store. The project is
 * one JSON document; every write is one transaction that validates every link.
 */
export function createServer(app: AppStore, appDir: string): McpServer {
  const server = new McpServer({ name: "Projects MCP App", version: "0.1.0" });

  const read = <T>(fn: (stored: ReturnType<typeof readProject>) => T) => app.read((db) => fn(readProject(db)));
  const write = <T>(fn: (current: Project | null) => { project: Project; result: T }) =>
    app.transact((db) => {
      const { project, result } = fn(readProject(db)?.project ?? null);
      writeProject(db, project);
      return result;
    });

  const tabArg = z.enum(TABS).optional().describe(`Tab to open: ${TABS.join(", ")}. Defaults to overview.`);
  const boardResult = (snapshot: Snapshot) => ({
    content: [{ type: "text" as const, text: summarize(snapshot) }],
    structuredContent: snapshot as unknown as Record<string, unknown>,
  });

  registerAppTool(
    server,
    "show_project_health",
    {
      title: "Project health",
      description:
        "Open the project health board: overall status and per-stream status, the plan as a Gantt chart with the " +
        "meetings held and the artifacts due on it, the meeting log, deliverables and client inputs, the stakeholder " +
        "map, problems, requirements, a traceability matrix and the RAID log.",
      inputSchema: z.object({ tab: tabArg }),
      annotations: { readOnlyHint: true },
      _meta: { ui: { resourceUri: HEALTH_URI }, "ai.agentarea/standalone": true },
    },
    async ({ tab }) => read((stored) => boardResult(snapshotOf(stored, tab ?? null))),
  );

  registerAppTool(
    server,
    "get_project_snapshot",
    {
      title: "Get project snapshot",
      description: "The project and its health today, for the board to reload.",
      inputSchema: z.object({}),
      annotations: { readOnlyHint: true },
      _meta: { ui: { resourceUri: HEALTH_URI, visibility: ["app"] } },
    },
    async () => read((stored) => boardResult(snapshotOf(stored, null))),
  );

  server.registerTool(
    "get_project_data",
    {
      title: "Get project data",
      description:
        "The stored project as JSON, every list with every field. Read it before update_project to see the ids in use.",
      inputSchema: z.object({
        collections: z.array(z.enum(COLLECTION_NAMES)).optional().describe("Only these lists; omit for the whole project"),
      }),
      annotations: { readOnlyHint: true },
    },
    async ({ collections }) =>
      read((stored) => {
        if (!stored) return { content: [{ type: "text" as const, text: "No project is loaded yet." }] };
        const { project } = stored;
        const picked = collections?.length
          ? Object.fromEntries(collections.map((name) => [name, project[name]]))
          : project;
        return { content: [{ type: "text" as const, text: JSON.stringify(picked, null, 1) }] };
      }),
  );

  server.registerTool(
    "load_project",
    {
      title: "Load project",
      description:
        "Replace the whole project: phases and tasks (the plan), scope areas, stakeholders, sources (protocols, " +
        "questionnaires, materials), meetings, deliverables, client inputs, problems, requirements and the RAID log. " +
        "Items link by id; a link to an id that does not exist refuses the load and names it. Dates are YYYY-MM-DD.",
      inputSchema: z.object({ project: projectSchema }),
      annotations: { readOnlyHint: false, destructiveHint: true, idempotentHint: true },
    },
    async ({ project }) => {
      await write(() => ({ project, result: null }));
      return read((stored) => boardResult(snapshotOf(stored, null)));
    },
  );

  server.registerTool(
    "update_project",
    {
      title: "Update project",
      description:
        "Change part of the project. `set` replaces top-level fields (name, client, summary, locale, timezone, asOf, " +
        "health; health null clears the lead's call). `upsert` merges items into a list by id: an existing item " +
        "keeps the fields you leave out, a new id adds the item. `remove` deletes items by id; links to them must go " +
        "in the same call. Lists: " +
        COLLECTION_NAMES.join(", ") +
        ". Fields are those get_project_data shows.",
      inputSchema: z.object({
        set: z
          .object({
            name: z.string().min(1),
            client: z.string(),
            summary: z.string(),
            locale: z.enum(["en", "ru"]),
            timezone: z.string(),
            asOf: z.string(),
            health: z.object({ rag: z.enum(["green", "amber", "red"]), note: z.string().default("") }).nullable(),
          })
          .partial()
          .optional(),
        upsert: collectionPatch("items").optional(),
        remove: collectionPatch("ids").optional(),
      }),
      annotations: { readOnlyHint: false, destructiveHint: true },
    },
    async ({ set, upsert, remove }) => {
      const changed = await write((current) => {
        if (!current) throw new Error("No project is loaded yet; call load_project first.");
        const next: Record<string, unknown> = { ...current };
        const notes: string[] = [];
        if (set) {
          const { health, ...rest } = set;
          Object.assign(next, rest);
          if (health === null) delete next.health;
          else if (health) next.health = health;
          notes.push(`set ${Object.keys(set).join(", ")}`);
        }
        for (const name of COLLECTION_NAMES) {
          const drop = new Set((remove as Partial<Record<Collection, string[]>> | undefined)?.[name] ?? []);
          const patches = (upsert as Partial<Record<Collection, Record<string, unknown>[]>> | undefined)?.[name] ?? [];
          if (!drop.size && !patches.length) continue;
          let items = (current[name] as Record<string, unknown>[]).filter((item) => !drop.has(item.id as string));
          let added = 0;
          let updated = 0;
          for (const patch of patches) {
            const at = items.findIndex((item) => item.id === patch.id);
            const merged = { ...(at >= 0 ? items[at] : {}), ...patch };
            const parsed = COLLECTIONS[name].safeParse(merged);
            if (!parsed.success) {
              throw new Error(`${name} "${patch.id}": ${parsed.error.issues.map((i) => `${i.path.join(".")} ${i.message}`).join("; ")}`);
            }
            if (at >= 0) {
              items = items.with(at, parsed.data as Record<string, unknown>);
              updated += 1;
            } else {
              items = [...items, parsed.data as Record<string, unknown>];
              added += 1;
            }
          }
          next[name] = items;
          notes.push(`${name}: +${added} ~${updated} -${drop.size}`);
        }
        return { project: projectSchema.parse(next), result: notes };
      });
      const snapshot = await read((stored) => snapshotOf(stored, null));
      return {
        content: [{ type: "text" as const, text: `Saved (${changed.join("; ") || "no change"}).\n\n${summarize(snapshot)}` }],
        structuredContent: snapshot as unknown as Record<string, unknown>,
      };
    },
  );

  server.registerTool(
    "trace_item",
    {
      title: "Trace item",
      description:
        "Follow one item's links both ways: a requirement to the problems it answers, the people who asked, the " +
        "meetings and documents it came from and the scope areas; a stakeholder to their meetings, problems and " +
        "requirements; a meeting to everything recorded in it.",
      inputSchema: z.object({ id: z.string().describe("Id of any item: requirement, problem, meeting, stakeholder, …") }),
      annotations: { readOnlyHint: true },
    },
    async ({ id }) =>
      read((stored) => {
        if (!stored) throw new Error("No project is loaded yet.");
        const found = findItem(stored.project, id);
        if (!found) throw new Error(`No item with id "${id}".`);
        const index = new TraceIndex(stored.project);
        const lines = [`${found.collection} ${id}: ${labelOf(found.item)}`];
        for (const [collection, linked] of index.neighbours(found)) {
          const names = linked.map((other) => {
            const item = (stored.project[collection] as Record<string, unknown>[]).find((x) => x.id === other)!;
            return `${other} ${labelOf(item)}`;
          });
          lines.push(`${collection} (${linked.length}): ${names.join("; ")}`);
        }
        if (lines.length === 1) lines.push("Nothing links to it and it links to nothing.");
        return { content: [{ type: "text" as const, text: lines.join("\n") }] };
      }),
  );

  registerAppResource(
    server,
    "Project health",
    HEALTH_URI,
    { mimeType: RESOURCE_MIME_TYPE, description: "Project health board: status, plan, meetings, artifacts, stakeholders and traceability" },
    async (): Promise<ReadResourceResult> => ({
      contents: [
        {
          uri: HEALTH_URI,
          mimeType: RESOURCE_MIME_TYPE,
          text: await fs.readFile(path.join(appDir, "health.html"), "utf-8"),
        },
      ],
    }),
  );

  return server;
}
