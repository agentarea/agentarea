import type { Database } from "bun:sqlite";
import type { Migration } from "@kit/store/store.ts";
import demo from "../data/demo.json" with { type: "json" };
import { projectSchema, validate, type Project } from "../shared/model.ts";

export const DB_FILE = "projects.sqlite";

/** Migration `i` brings the schema to version `i + 1`. Never edit one that has shipped: append. */
export const MIGRATIONS: Migration[] = [
  (db) =>
    db.run(`
      CREATE TABLE project (
        id         INTEGER PRIMARY KEY CHECK (id = 1),
        data       TEXT NOT NULL,
        updated_at TEXT NOT NULL
      );
    `),
];

/** The stored project and when it last changed, or null before one is loaded. */
export function readProject(db: Database): { project: Project; updatedAt: string } | null {
  const row = db.query("SELECT data, updated_at FROM project WHERE id = 1").get() as
    | { data: string; updated_at: string }
    | null;
  if (!row) return null;
  return { project: projectSchema.parse(JSON.parse(row.data)), updatedAt: row.updated_at };
}

/** Replaces the stored project. Refuses one with dangling links or duplicate ids, naming each. */
export function writeProject(db: Database, project: Project): string {
  const errors = validate(project);
  if (errors.length) {
    throw new Error(`The project was not saved: ${errors.length} problem(s):\n- ${errors.slice(0, 40).join("\n- ")}`);
  }
  const updatedAt = new Date().toISOString();
  db.run(
    "INSERT INTO project (id, data, updated_at) VALUES (1, ?1, ?2) ON CONFLICT (id) DO UPDATE SET data = ?1, updated_at = ?2",
    [JSON.stringify(project), updatedAt],
  );
  return updatedAt;
}

/** A fictional engagement, written only into a new database and only with AGENTAREA_MCP_SEED_DEMO=1. */
export const seedDemo: Migration = (db) => {
  writeProject(db, projectSchema.parse(demo));
};
