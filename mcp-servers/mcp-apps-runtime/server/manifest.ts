// app.yaml: what an app keeps and what it reminds of. The runtime makes the app's tools from it.
import { z } from "zod";

const KEY = /^[a-z][a-z0-9_]{0,30}$/;
const FIELD_TYPES = ["text", "long", "number", "money", "date", "yes_no", "choice", "file", "link"] as const;
/** Fields the runtime writes itself. */
const OWN_FIELDS = ["id", "created_at", "updated_at"];

const field = z
  .strictObject({
    type: z.enum(FIELD_TYPES),
    title: z.string().min(1),
    required: z.boolean().default(false),
    options: z.array(z.string()).min(1).optional(),
    table: z.string().optional(),
  })
  .refine((f) => f.type !== "choice" || f.options, "a choice lists its options")
  .refine((f) => f.type !== "link" || f.table, "a link names its table");
const table = z.strictObject({ title: z.string().min(1), fields: z.record(z.string().regex(KEY), field) });
const reminder = z.strictObject({
  table: z.string(),
  date: z.string(),
  days_before: z.number().int().min(0).max(365).default(0),
  unless: z.record(z.string(), z.union([z.string(), z.number(), z.boolean()])).default({}),
  text: z.string().min(1),
});
const manifest = z.strictObject({
  name: z.string().min(1).max(60),
  about: z.string().min(1).max(300),
  lang: z.string().regex(/^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$/).default("en"),
  tables: z.record(z.string().regex(KEY), table),
  reminders: z.record(z.string().regex(KEY), reminder).default({}),
});

export type Field = z.infer<typeof field>;
export type Manifest = z.infer<typeof manifest>;

/** The names a reminder's text puts in braces. */
export const TEXT_FIELDS = /\{(\w+)\}/g;

export function parseManifest(yaml: string): Manifest {
  let raw: unknown;
  try {
    raw = Bun.YAML.parse(yaml);
  } catch (error) {
    throw new Error(`app.yaml is not YAML: ${error instanceof Error ? error.message : String(error)}`);
  }
  const parsed = manifest.safeParse(raw);
  if (!parsed.success) {
    throw new Error(`app.yaml: ${parsed.error.issues.map((i) => `${i.path.join(".") || "file"}: ${i.message}`).join("; ")}`);
  }
  const m = parsed.data;
  for (const [t, def] of Object.entries(m.tables)) {
    for (const [k, f] of Object.entries(def.fields)) {
      if (OWN_FIELDS.includes(k)) throw new Error(`app.yaml: ${t}.${k}: the runtime keeps this field itself`);
      if (f.table && !m.tables[f.table]) throw new Error(`app.yaml: ${t}.${k}: there is no table ${f.table}`);
    }
  }
  for (const [name, r] of Object.entries(m.reminders)) {
    const fields = m.tables[r.table]?.fields;
    if (fields?.[r.date]?.type !== "date") throw new Error(`app.yaml: reminders.${name}: ${r.table}.${r.date} is not a date field`);
    for (const k of [...Object.keys(r.unless), ...Array.from(r.text.matchAll(TEXT_FIELDS), (found) => found[1]!)]) {
      if (!fields[k]) throw new Error(`app.yaml: reminders.${name}: ${r.table} has no field ${k}`);
    }
  }
  return m;
}

/** A field as a tool's input. */
export function fieldInput(f: Field): z.ZodType {
  switch (f.type) {
    case "number":
    case "money":
      return z.number().describe(f.title);
    case "yes_no":
      return z.boolean().describe(f.title);
    case "choice":
      return z.enum(f.options as [string, ...string[]]).describe(f.title);
    case "date":
      return z.iso.date().describe(`${f.title}, YYYY-MM-DD`);
    case "link":
      return z.string().describe(`${f.title}, the id of a record in ${f.table}`);
    case "file":
      return z.string().describe(`${f.title}, a file id from save_file`);
    case "text":
    case "long":
      return z.string().describe(f.title);
  }
}
