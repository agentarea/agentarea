import type { Caller } from "@kit/context/caller.ts";
import { startDevStorage, type DevStorage } from "@kit/store/dev-server.ts";
import { openAppStore, type AppStore } from "@kit/store/store.ts";
import { Client, StreamableHTTPClientTransport } from "@modelcontextprotocol/client";
import { createMcpHandler } from "@modelcontextprotocol/server";
import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { DB_FILE, dueReminders, MIGRATIONS } from "./db.ts";
import { parseManifest } from "./manifest.ts";
import { createServer } from "./server.ts";

const APP = `
name: Contractors
about: Who works for us and until when
tables:
  firms:
    title: Firms
    fields:
      name: { type: text, title: Name, required: true }
  contracts:
    title: Contracts
    fields:
      firm: { type: link, title: Firm, table: firms, required: true }
      ends: { type: date, title: Ends }
      done: { type: yes_no, title: Done }
      sum: { type: money, title: Sum }
      scan: { type: file, title: Scan }
reminders:
  ending: { table: contracts, date: ends, days_before: 7, unless: { done: true }, text: "Ends {ends}: {firm}" }
`;
const SCREEN = "<h1>Contractors</h1>";

let storage: DevStorage;
let store: AppStore;
beforeEach(async () => {
  storage = startDevStorage({ dir: fs.mkdtempSync(path.join(os.tmpdir(), "app-runtime-")), instanceId: "inst-1", token: "t" });
  const env = { MCP_MANAGER_URL: storage.managerUrl, MCP_INSTANCE_ID: "inst-1", MCP_STORAGE_TOKEN: "t" };
  store = await openAppStore({ file: DB_FILE, migrations: MIGRATIONS, env });
});
afterEach(() => storage.stop());

const person: Caller = { kind: "user", id: "u1", email: "ann@example.com", workspaceId: "w1" };
const builder: Caller = { ...person, manage: true };

async function as(caller: Caller | null) {
  const handler = createMcpHandler(() => createServer(store, { caller, callerRequired: true, head: "<style></style>" }), { legacy: "stateless" });
  const client = new Client({ name: "test", version: "1" });
  await client.connect(
    new StreamableHTTPClientTransport(new URL("http://app.test/mcp"), {
      fetch: async (url, init) => handler.fetch(new Request(url, init)),
    }),
  );
  return {
    tools: async () => (await client.listTools()).tools.map((t) => t.name),
    screen: async () => (await client.readResource({ uri: "ui://app/screen.html" })).contents[0] as { text: string },
    call: async (name: string, args: Record<string, unknown> = {}) => {
      const result = await client.callTool({ name, arguments: args });
      const text = (result.content as { text: string }[]).map((c) => c.text).join("");
      return { failed: result.isError === true, text, data: result.structuredContent as Record<string, any> };
    },
  };
}
const publish = async (app_yaml = APP, screen_html = SCREEN, note = "first") =>
  (await as(builder)).call("app_publish", { app_yaml, screen_html, note });

describe("building", () => {
  test("only a call the platform makes for an editor sees the build tools", async () => {
    expect(await (await as(builder)).tools()).toEqual(["app_publish", "app_source", "app_versions", "app_use_version"]);
    expect(await (await as(person)).tools()).toEqual([]);
    await publish();
    expect((await (await as(person)).tools()).filter((name) => name.startsWith("app_"))).toEqual([]);
    const refused = await (await as(person)).call("app_publish", { app_yaml: APP, screen_html: SCREEN, note: "" }).catch((e: Error) => e);
    expect(refused instanceof Error || refused.failed).toBe(true);
  });

  test("a wrong app.yaml is refused with what is wrong, and the published version stays", async () => {
    await publish();
    const cases: [string, string][] = [
      ["name: [", "not YAML"],
      ["name: X", "about"],
      [APP.replace("table: firms,", "table: gone,"), "contracts.firm: there is no table gone"],
      [APP.replace("sum: { type: money", "id: { type: money"), "contracts.id: the runtime keeps this field itself"],
      [APP.replace("date: ends", "date: sum"), "contracts.sum is not a date field"],
      [APP.replace("{firm}", "{who}"), "contracts has no field who"],
    ];
    for (const [yaml, reason] of cases) {
      const result = await publish(yaml);
      expect(result.failed).toBe(true);
      expect(result.text).toContain(reason);
    }
    expect((await (await as(builder)).call("app_source")).data).toMatchObject({ version: 1, app_yaml: APP });
  });

  test("an earlier version comes back with the data as it is", async () => {
    await publish();
    const app = await as(person);
    await app.call("add_firms", { name: "Roofers" });
    await publish(APP.replace("name: Contractors", "name: Crews"), "<h1>Crews</h1>", "renamed");
    expect((await (await as(person)).screen()).text).toContain("<h1>Crews</h1>");
    await (await as(builder)).call("app_use_version", { version: 1 });
    expect((await (await as(person)).screen()).text).toContain("<h1>Contractors</h1>");
    expect((await (await as(person)).call("list_firms")).data.rows).toHaveLength(1);
    const { versions } = (await (await as(builder)).call("app_versions")).data;
    expect(versions.map((v: any) => [v.version, v.note, v.live, v.who])).toEqual([
      [2, "renamed", false, "ann@example.com"],
      [1, "first", true, "ann@example.com"],
    ]);
    expect((await (await as(builder)).call("app_use_version", { version: 9 })).text).toContain("There is no version 9");
  });
});

describe("the published app", () => {
  beforeEach(async () => void (await publish()));

  test("a call that does not say who it is for reads and changes nothing", async () => {
    const app = await as(null);
    expect(await app.tools()).toContain("add_firms");
    for (const [name, args] of [["open", {}], ["list_firms", {}], ["add_firms", { name: "X" }]] as const) {
      expect((await app.call(name, args)).failed).toBe(true);
    }
  });

  test("records change field by field and keep who changed them", async () => {
    const app = await as(person);
    const firm = (await app.call("add_firms", { name: "Roofers" })).data.row;
    const added = (await app.call("add_contracts", { firm: firm.id, sum: 100, ends: "2026-12-31" })).data.row;
    const agent = await as({ kind: "agent", id: "a1", workspaceId: "w1" });
    const changed = (await agent.call("change_contracts", { id: added.id, sum: null, done: true })).data.row;
    expect(changed).toMatchObject({ firm: firm.id, ends: "2026-12-31", done: true });
    expect(changed).not.toHaveProperty("sum");
    await app.call("remove_contracts", { id: added.id });
    const { history } = (await app.call("get_history", { id: added.id })).data;
    expect(history.map((h: any) => [h.op, h.who])).toEqual([["remove", "ann@example.com"], ["change", "agent:a1"], ["add", "ann@example.com"]]);
    expect(history[1].before.sum).toBe(100);
  });

  test("a value of the wrong type, an unknown field and a link to nothing are refused", async () => {
    const app = await as(person);
    for (const args of [{ firm: "none" }, { firm: 1 }, {}, { firm: "none", ends: "31.12.2026" }, { firm: "none", colour: "red" }]) {
      expect((await app.call("add_contracts", args)).failed).toBe(true);
    }
    expect((await app.call("list_contracts")).data.rows).toEqual([]);
  });

  test("a file is kept and read back by its id", async () => {
    const app = await as(person);
    const { id } = (await app.call("save_file", { name: "scan.png", data_url: "data:image/png;base64,AAAA" })).data;
    expect((await app.call("get_file", { id })).data).toEqual({ id, name: "scan.png", data_url: "data:image/png;base64,AAAA" });
  });

  test("a reminder comes once per record and date, and not for a finished one", async () => {
    const app = await as(person);
    const firm = (await app.call("add_firms", { name: "Roofers" })).data.row;
    await app.call("add_contracts", { firm: firm.id, ends: "2026-12-31" });
    await app.call("add_contracts", { firm: firm.id, ends: "2026-12-31", done: true });
    const m = parseManifest(APP);
    const due = (day: string) => store.transact((db) => dueReminders(db, m, day).map((r) => r.text));
    expect(await due("2026-12-23")).toEqual([]);
    expect(await due("2026-12-24")).toEqual(["Ends 2026-12-31: Roofers"]);
    expect(await due("2026-12-25")).toHaveLength(1);
  });
});
