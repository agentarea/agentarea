// window.app, all a screen sees. Every call is one of the app's own tools, made as whoever is looking.
import { App, applyDocumentTheme, applyHostStyleVariables } from "@modelcontextprotocol/ext-apps";

type Row = Record<string, unknown> & { id: string };
type Rows = Record<string, Row[]>;
type Start = { name: string; me: string; tables: Record<string, unknown>; rows: Rows };

const REFRESH_MS = 15_000;
/** An image longer than this as a data URL is scaled down before it is saved. */
const LARGE_IMAGE_CHARS = 400_000;
const IMAGE_SIDE = 1600;

const host = new App({ name: "screen", version: "1" }, {});
const listeners = new Set<() => void>();
let rows: Rows = {};
let begin!: (start: Start) => void;
const started = new Promise<Start>((resolve) => (begin = resolve));

async function call<T>(name: string, args: Record<string, unknown> = {}): Promise<T> {
  await started;
  const result = await host.callServerTool({ name, arguments: args });
  if (result.isError) {
    const text = (result.content as { text?: string }[]).map((part) => part.text ?? "").join(" ");
    throw new Error(text || `${name} failed`);
  }
  return result.structuredContent as T;
}

const tell = () => listeners.forEach((listener) => listener());
const setRows = (table: string, change: (list: Row[]) => Row[]) => {
  rows = { ...rows, [table]: change(rows[table] ?? []) };
  tell();
};

/** Shows what others changed meanwhile. */
async function refresh() {
  const { rows: fresh } = await call<Start>("open");
  if (JSON.stringify(fresh) === JSON.stringify(rows)) return;
  rows = fresh;
  tell();
}

type Look = { theme?: "light" | "dark"; styles?: { variables?: Parameters<typeof applyHostStyleVariables>[0] } };
const applyLook = (look?: Look) => {
  if (look?.theme) applyDocumentTheme(look.theme);
  if (look?.styles?.variables) applyHostStyleVariables(look.styles.variables);
};

applyDocumentTheme(matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
host.addEventListener("toolresult", (result) => {
  const start = result.structuredContent as Start | undefined;
  if (!start?.rows) return;
  rows = start.rows;
  begin(start);
});
host.addEventListener("hostcontextchanged", (look) => applyLook(look as Look));
host.onteardown = async () => ({});
host.connect().then(
  () => applyLook(host.getHostContext() as Look | undefined),
  (error: unknown) => console.error("The host did not answer", error),
);
setInterval(() => {
  if (!document.hidden) refresh().catch((error: unknown) => console.error("Refreshing the app failed", error));
}, REFRESH_MS);

const readAsDataUrl = (file: File) =>
  new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result as string);
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });

async function dataUrlOf(file: File): Promise<string> {
  const raw = await readAsDataUrl(file);
  if (!file.type.startsWith("image/") || raw.length < LARGE_IMAGE_CHARS) return raw;
  const image = new Image();
  image.src = raw;
  await image.decode();
  const scale = Math.min(1, IMAGE_SIDE / Math.max(image.width, image.height));
  const canvas = document.createElement("canvas");
  canvas.width = image.width * scale;
  canvas.height = image.height * scale;
  canvas.getContext("2d")!.drawImage(image, 0, 0, canvas.width, canvas.height);
  return canvas.toDataURL("image/jpeg", 0.8);
}

const app = {
  ready: started.then(({ name, me, tables }) => ({ name, me, tables })),
  list: (table: string): Row[] => rows[table] ?? [],
  async add(table: string, fields: Record<string, unknown>) {
    const { row } = await call<{ row: Row }>(`add_${table}`, fields);
    setRows(table, (list) => [row, ...list]);
    return row;
  },
  async change(table: string, id: string, fields: Record<string, unknown>) {
    const { row } = await call<{ row: Row }>(`change_${table}`, { id, ...fields });
    setRows(table, (list) => list.map((r) => (r.id === id ? row : r)));
    return row;
  },
  async remove(table: string, id: string) {
    await call(`remove_${table}`, { id });
    setRows(table, (list) => list.filter((r) => r.id !== id));
  },
  history: async (id: string) => (await call<{ history: unknown[] }>("get_history", { id })).history,
  saveFile: async (file: File) => (await call<{ id: string }>("save_file", { name: file.name, data_url: await dataUrlOf(file) })).id,
  fileUrl: async (id: string) => (await call<{ data_url: string }>("get_file", { id })).data_url,
  /** Calls draw once the data is there and after every change, others' too. */
  onChange(draw: () => void) {
    listeners.add(draw);
    void started.then(draw);
  },
};
Object.assign(window, { app });
