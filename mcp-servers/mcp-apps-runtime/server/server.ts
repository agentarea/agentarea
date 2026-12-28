import { registerAppResource, registerAppTool, RESOURCE_MIME_TYPE } from "@modelcontextprotocol/ext-apps/server";
import type { Caller } from "@kit/context/caller.ts";
import type { AppStore } from "@kit/store/store.ts";
import { McpServer } from "@modelcontextprotocol/server";
import { z } from "zod";
import * as db from "./db.ts";
import { fieldInput, parseManifest, type Manifest } from "./manifest.ts";

const SCREEN_URI = "ui://app/screen.html";
const READ = { readOnlyHint: true };
const WRITE = { readOnlyHint: false, destructiveHint: false };
/** Of a file as a data URL, which is a third longer than its bytes. */
const MAX_FILE_CHARS = 2_000_000;
const MAX_SCREEN_CHARS = 400_000;

export type ServerOptions = {
  /** Who the request is for; null when it carries no caller context. */
  caller: Caller | null;
  /** The platform signs every call: one without a caller may only list the tools. */
  callerRequired: boolean;
  /** What every screen's page starts with: the theme and window.app. */
  head: string;
};

const answer = (text: string, data: Record<string, unknown> = {}) => ({
  content: [{ type: "text" as const, text }],
  structuredContent: data,
});

const escapeAttribute = (text: string) => text.replaceAll("&", "&amp;").replaceAll('"', "&quot;").replaceAll("<", "&lt;");

const page = (head: string, lang: string, screen: string) =>
  `<!doctype html><html lang="${escapeAttribute(lang)}"><head><meta charset="utf-8">` +
  `<meta name="viewport" content="width=device-width, initial-scale=1"><meta name="color-scheme" content="light dark">` +
  `${head}</head><body>${screen}</body></html>`;

/**
 * The server of one request. Its tools are the published app's own; the
 * tools that build the app are there only for a call the platform makes for a
 * person it checked may edit the app.
 */
export async function createServer(store: AppStore, options: ServerOptions): Promise<McpServer> {
  const live = await store.read(db.currentVersion);
  const manifest = live && parseManifest(live.app_yaml);
  const server = new McpServer(
    { name: manifest?.name ?? "Empty app", version: String(live?.n ?? 0) },
    manifest ? { instructions: manifest.about } : undefined,
  );
  const who = (): string => {
    const { caller } = options;
    if (caller) return caller.email ?? `${caller.kind}:${caller.id}`;
    if (options.callerRequired) throw new Error("This call does not say who it is for");
    return "local";
  };
  if (options.caller?.manage || !options.callerRequired) registerBuildTools(server, store, who);
  if (live && manifest) registerApp(server, store, { manifest, who, html: page(options.head, manifest.lang, live.screen_html) });
  return server;
}

function registerBuildTools(server: McpServer, store: AppStore, who: () => string) {
  server.registerTool(
    "app_publish",
    {
      description: "Check and publish a new version of the app. Its data stays.",
      inputSchema: z.object({ app_yaml: z.string(), screen_html: z.string().max(MAX_SCREEN_CHARS), note: z.string() }),
      annotations: WRITE,
    },
    async (files) => {
      parseManifest(files.app_yaml);
      if (!/<\w/.test(files.screen_html)) throw new Error("screen.html has no markup");
      const by = who();
      const version = await store.transact((d) => db.publishVersion(d, { ...files, who: by }));
      return answer(`Published version ${version}`, { version });
    },
  );
  server.registerTool(
    "app_source",
    { description: "The app's published app.yaml and screen.html.", inputSchema: z.object({}), annotations: READ },
    async () => {
      const live = await store.read(db.currentVersion);
      if (!live) return answer("Nothing is published yet");
      const { n: version, app_yaml, screen_html, note } = live;
      return answer(`Version ${version}`, { version, note, app_yaml, screen_html });
    },
  );
  server.registerTool(
    "app_versions",
    { description: "The app's versions, newest first.", inputSchema: z.object({}), annotations: READ },
    async () => {
      const versions = (await store.read(db.listVersions)).map(({ n, live, ...v }) => ({ version: n, ...v, live: live === 1 }));
      return answer(`${versions.length} versions`, { versions });
    },
  );
  server.registerTool(
    "app_use_version",
    { description: "Publish an earlier version again. The data stays.", inputSchema: z.object({ version: z.number().int() }), annotations: WRITE },
    async ({ version }) => {
      who();
      await store.transact((d) => db.useVersion(d, version));
      return answer(`Version ${version} is published`, { version });
    },
  );
}

type App = { manifest: Manifest; who: () => string; html: string };

function registerApp(server: McpServer, store: AppStore, { manifest: m, who, html }: App) {
  registerAppTool(
    server,
    "open",
    {
      title: m.name,
      description: m.about,
      inputSchema: z.object({}),
      annotations: READ,
      _meta: { ui: { resourceUri: SCREEN_URI }, "ai.agentarea/standalone": true, "ai.agentarea/built-from-files": true },
    },
    async () => {
      const me = who();
      const rows = await store.read((d) => Object.fromEntries(Object.keys(m.tables).map((t) => [t, db.listRows(d, t)])));
      const counts = Object.entries(rows).map(([t, list]) => `${m.tables[t]!.title}: ${list.length}`);
      return answer([m.name, ...counts].join("\n"), { name: m.name, me, tables: m.tables, rows });
    },
  );
  registerAppResource(server, m.name, SCREEN_URI, { mimeType: RESOURCE_MIME_TYPE }, async () => ({
    contents: [{ uri: SCREEN_URI, mimeType: RESOURCE_MIME_TYPE, text: html }],
  }));

  for (const [name, table] of Object.entries(m.tables)) {
    const fields = Object.entries(table.fields);
    const added = Object.fromEntries(fields.map(([k, f]) => [k, f.required ? fieldInput(f) : fieldInput(f).optional()]));
    const changed = Object.fromEntries(
      fields.map(([k, f]) => [k, f.required ? fieldInput(f).optional() : fieldInput(f).nullable().optional()]),
    );
    server.registerTool(
      `list_${name}`,
      { title: `List: ${table.title}`, description: `Every record of «${table.title}», newest first.`, inputSchema: z.object({}), annotations: READ },
      async () => {
        who();
        const rows = await store.read((d) => db.listRows(d, name));
        return answer(JSON.stringify(rows), { rows });
      },
    );
    server.registerTool(
      `add_${name}`,
      { title: `Add: ${table.title}`, description: `Add a record to «${table.title}».`, inputSchema: z.strictObject(added), annotations: WRITE },
      async (data) => {
        const by = who();
        const row = await store.transact((d) => db.addRow(d, m, name, data as Record<string, unknown>, by));
        return answer(JSON.stringify(row), { row });
      },
    );
    server.registerTool(
      `change_${name}`,
      {
        title: `Change: ${table.title}`,
        description: `Change a record of «${table.title}»: give only the fields that change, null clears one.`,
        inputSchema: z.strictObject({ id: z.string(), ...changed }),
        annotations: WRITE,
      },
      async ({ id, ...data }) => {
        const by = who();
        const row = await store.transact((d) => db.changeRow(d, m, name, id as string, data, by));
        return answer(JSON.stringify(row), { row });
      },
    );
    server.registerTool(
      `remove_${name}`,
      {
        title: `Remove: ${table.title}`,
        description: `Remove a record of «${table.title}». Its history stays.`,
        inputSchema: z.strictObject({ id: z.string() }),
        annotations: { ...WRITE, destructiveHint: true },
      },
      async ({ id }) => {
        const by = who();
        await store.transact((d) => db.removeRow(d, name, id, by));
        return answer(`Removed ${id}`, { id });
      },
    );
  }

  server.registerTool(
    "get_history",
    { title: "Record history", description: "Who changed a record, when and how, newest first.", inputSchema: z.object({ id: z.string() }), annotations: READ },
    async ({ id }) => {
      who();
      const history = await store.read((d) => db.rowHistory(d, id));
      return answer(JSON.stringify(history), { history });
    },
  );
  if (Object.values(m.tables).some((t) => Object.values(t.fields).some((f) => f.type === "file"))) {
    server.registerTool(
      "save_file",
      {
        title: "Save a file",
        description: "Save a file and get its id, which a file field takes.",
        inputSchema: z.object({ name: z.string().max(255), data_url: z.string().startsWith("data:").max(MAX_FILE_CHARS) }),
        annotations: WRITE,
      },
      async ({ name, data_url }) => {
        who();
        const id = await store.transact((d) => db.saveFile(d, name, data_url));
        return answer(id, { id, name });
      },
    );
    server.registerTool(
      "get_file",
      { title: "Get a file", description: "A saved file by its id, as a data URL.", inputSchema: z.object({ id: z.string() }), annotations: READ },
      async ({ id }) => {
        who();
        const file = await store.read((d) => db.getFile(d, id));
        return answer(file.name, { ...file });
      },
    );
  }
  if (Object.keys(m.reminders).length > 0) {
    server.registerTool(
      "due_reminders",
      {
        title: "Due reminders",
        description: "The app's reminders whose day has come, newest first, each once under its own id. A stream can poll this tool.",
        inputSchema: z.object({}),
        annotations: READ,
      },
      async () => {
        const items = await store.transact((d) => db.dueReminders(d, m));
        return answer(items.map((i) => i.text).join("\n") || "No reminders are due", { items });
      },
    );
  }
}
