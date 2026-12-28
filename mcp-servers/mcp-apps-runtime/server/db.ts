import type { Database } from "bun:sqlite";
import type { Migration } from "@kit/store/store.ts";
import { TEXT_FIELDS, type Manifest } from "./manifest.ts";

export const DB_FILE = "app.sqlite";
export const MIGRATIONS: Migration[] = [
  (db) =>
    db.run(`
  CREATE TABLE versions (n INTEGER PRIMARY KEY, app_yaml TEXT NOT NULL, screen_html TEXT NOT NULL, note TEXT NOT NULL, who TEXT NOT NULL, at TEXT NOT NULL);
  CREATE TABLE current  (id INTEGER PRIMARY KEY CHECK (id = 1), n INTEGER NOT NULL REFERENCES versions (n));
  CREATE TABLE rows     (id TEXT PRIMARY KEY, tbl TEXT NOT NULL, data TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
  CREATE INDEX rows_tbl ON rows (tbl, created_at);
  CREATE TABLE history  (seq INTEGER PRIMARY KEY, tbl TEXT NOT NULL, row TEXT NOT NULL, op TEXT NOT NULL, before TEXT, after TEXT, who TEXT NOT NULL, at TEXT NOT NULL);
  CREATE INDEX history_row ON history (row, seq);
  CREATE TABLE files    (id TEXT PRIMARY KEY, name TEXT NOT NULL, data_url TEXT NOT NULL);
  CREATE TABLE sent     (id TEXT PRIMARY KEY, title TEXT NOT NULL, text TEXT NOT NULL, created_at TEXT NOT NULL);
`),
];

export type Version = { n: number; app_yaml: string; screen_html: string; note: string; who: string; at: string };
export type VersionInfo = Pick<Version, "n" | "note" | "who" | "at"> & { live: number };
export type Row = { id: string; created_at: string; updated_at: string } & Record<string, unknown>;
export type Change = { op: "add" | "change" | "remove"; before: Fields | null; after: Fields | null; who: string; at: string };
export type AppFile = { id: string; name: string; data_url: string };
type Fields = Record<string, unknown>;
type StoredRow = { id: string; data: string; created_at: string; updated_at: string };

const now = () => new Date().toISOString();
const newId = () => crypto.randomUUID().slice(0, 13);
const toRow = (r: StoredRow): Row => ({ ...JSON.parse(r.data), id: r.id, created_at: r.created_at, updated_at: r.updated_at });

export const currentVersion = (db: Database) =>
  db.query("SELECT v.* FROM versions v JOIN current c ON c.n = v.n").get() as Version | null;

export const listVersions = (db: Database) =>
  db.query("SELECT n, note, who, at, n = (SELECT n FROM current) AS live FROM versions ORDER BY n DESC").all() as VersionInfo[];

export function useVersion(db: Database, n: number) {
  if (!db.query("SELECT 1 FROM versions WHERE n = ?").get(n)) throw new Error(`There is no version ${n}`);
  db.run("INSERT INTO current VALUES (1, ?) ON CONFLICT (id) DO UPDATE SET n = excluded.n", [n]);
}

export function publishVersion(db: Database, v: Omit<Version, "n" | "at">): number {
  const { n } = db.query("SELECT coalesce(max(n), 0) + 1 AS n FROM versions").get() as { n: number };
  db.run("INSERT INTO versions VALUES (?, ?, ?, ?, ?, ?)", [n, v.app_yaml, v.screen_html, v.note, v.who, now()]);
  useVersion(db, n);
  return n;
}

export const listRows = (db: Database, tbl: string) =>
  (db.query("SELECT * FROM rows WHERE tbl = ? ORDER BY created_at DESC, id").all(tbl) as StoredRow[]).map(toRow);

export function getRow(db: Database, tbl: string, id: string): Row {
  const found = db.query("SELECT * FROM rows WHERE tbl = ? AND id = ?").get(tbl, id) as StoredRow | null;
  if (!found) throw new Error(`There is no record ${id} in ${tbl}`);
  return toRow(found);
}

function record(db: Database, tbl: string, id: string, op: Change["op"], before: Fields | null, after: Fields | null, who: string) {
  db.run("INSERT INTO history (tbl, row, op, before, after, who, at) VALUES (?, ?, ?, ?, ?, ?, ?)", [
    tbl, id, op, before && JSON.stringify(before), after && JSON.stringify(after), who, now(),
  ]);
}

function checkReferences(db: Database, m: Manifest, tbl: string, data: Fields) {
  for (const [k, f] of Object.entries(m.tables[tbl]!.fields)) {
    const value = data[k];
    if (value === undefined || value === null) continue;
    if (f.type === "link") getRow(db, f.table!, String(value));
    if (f.type === "file") getFile(db, String(value));
  }
}

const fieldsOf = ({ id: _id, created_at: _created, updated_at: _updated, ...fields }: Row): Fields => fields;

export function addRow(db: Database, m: Manifest, tbl: string, data: Fields, who: string): Row {
  checkReferences(db, m, tbl, data);
  const id = newId();
  const at = now();
  db.run("INSERT INTO rows VALUES (?, ?, ?, ?, ?)", [id, tbl, JSON.stringify(data), at, at]);
  record(db, tbl, id, "add", null, data, who);
  return getRow(db, tbl, id);
}

/** Changes the fields given; null clears one. */
export function changeRow(db: Database, m: Manifest, tbl: string, id: string, data: Fields, who: string): Row {
  const before = fieldsOf(getRow(db, tbl, id));
  checkReferences(db, m, tbl, data);
  const after = Object.fromEntries(Object.entries({ ...before, ...data }).filter(([, v]) => v !== null));
  db.run("UPDATE rows SET data = ?, updated_at = ? WHERE id = ?", [JSON.stringify(after), now(), id]);
  record(db, tbl, id, "change", before, after, who);
  return getRow(db, tbl, id);
}

export function removeRow(db: Database, tbl: string, id: string, who: string) {
  record(db, tbl, id, "remove", fieldsOf(getRow(db, tbl, id)), null, who);
  db.run("DELETE FROM rows WHERE id = ?", [id]);
}

export function rowHistory(db: Database, id: string): Change[] {
  const rows = db.query("SELECT op, before, after, who, at FROM history WHERE row = ? ORDER BY seq DESC LIMIT 100").all(id) as (Omit<
    Change,
    "before" | "after"
  > & { before: string | null; after: string | null })[];
  return rows.map((r) => ({ ...r, before: r.before && JSON.parse(r.before), after: r.after && JSON.parse(r.after) }));
}

export function saveFile(db: Database, name: string, dataUrl: string): string {
  const id = newId();
  db.run("INSERT INTO files VALUES (?, ?, ?)", [id, name, dataUrl]);
  return id;
}

export function getFile(db: Database, id: string): AppFile {
  const found = db.query("SELECT id, name, data_url FROM files WHERE id = ?").get(id) as AppFile | null;
  if (!found) throw new Error(`There is no file ${id}`);
  return found;
}

export type Reminder = { id: string; title: string; text: string; created_at: string };

/** Records the reminders whose day has come, each record's date once, and lists the last ones. */
export function dueReminders(db: Database, m: Manifest, today = now().slice(0, 10)): Reminder[] {
  for (const [name, r] of Object.entries(m.reminders)) {
    const fields = m.tables[r.table]!.fields;
    for (const row of listRows(db, r.table)) {
      const date = row[r.date];
      if (typeof date !== "string" || Object.entries(r.unless).some(([k, v]) => row[k] === v)) continue;
      const from = new Date(Date.parse(date) - r.days_before * 86_400_000).toISOString().slice(0, 10);
      if (today < from) continue;
      const text = r.text.replace(TEXT_FIELDS, (_, k: string) => shown(db, m, fields[k]!, row[k]));
      db.run("INSERT OR IGNORE INTO sent VALUES (?, ?, ?, ?)", [`${name}:${row.id}:${date}`, m.name, text, now()]);
    }
  }
  return db.query("SELECT * FROM sent ORDER BY created_at DESC, id LIMIT 100").all() as Reminder[];
}

/** A value as a reminder's text shows it; a link is its record's first field. */
function shown(db: Database, m: Manifest, f: Manifest["tables"][string]["fields"][string], value: unknown): string {
  if (value === undefined) return "—";
  if (f.type !== "link") return String(value);
  const linked = db.query("SELECT * FROM rows WHERE tbl = ? AND id = ?").get(f.table!, String(value)) as StoredRow | null;
  const first = Object.keys(m.tables[f.table!]!.fields)[0];
  return String((linked && first && toRow(linked)[first]) ?? "—");
}
