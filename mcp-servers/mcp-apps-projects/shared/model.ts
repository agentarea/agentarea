import { z } from "zod";

/**
 * One delivery project as a consultancy or integrator runs it: the plan, the
 * meetings held with the client, what we deliver and what we wait for, the
 * people involved, and what was found (problems, requirements, risks,
 * decisions), each tied to the source it came from.
 *
 * Every link between items is an id; `validate` refuses a dataset with a
 * dangling one, so the traceability views never show a link that leads nowhere.
 */

const day = z.string().regex(/^\d{4}-\d{2}-\d{2}$/, "a date, YYYY-MM-DD");
const id = z.string().min(1).max(80);
const ids = z.array(id).default([]);
const text = z.string().default("");

export const LOCALES = ["en", "ru"] as const;
export const RAG = ["green", "amber", "red"] as const;
export const PHASE_STATUSES = ["planned", "active", "done", "at_risk", "blocked"] as const;
export const TASK_STATUSES = ["not_started", "in_progress", "done", "at_risk", "blocked"] as const;
export const MEETING_STATUSES = ["planned", "held", "documented", "moved", "cancelled"] as const;
export const DELIVERABLE_STATUSES = ["not_started", "in_progress", "review", "accepted"] as const;
export const INPUT_STATUSES = ["requested", "promised", "partial", "received", "not_needed"] as const;
export const SEVERITIES = ["critical", "high", "medium", "low"] as const;
export const PROBLEM_STATUSES = ["open", "confirmed", "addressed", "rejected"] as const;
export const PRIORITIES = ["must", "should", "could", "tbd"] as const;
export const REQUIREMENT_STATUSES = ["proposed", "agreed", "disputed", "deferred", "rejected"] as const;
export const RAID_TYPES = ["risk", "issue", "decision", "question", "contradiction", "assumption"] as const;
export const RAID_STATUSES = ["open", "closed"] as const;
export const LEVELS = ["high", "medium", "low"] as const;
export const ATTITUDES = ["champion", "supporter", "neutral", "skeptic", "unknown"] as const;
export const SOURCE_KINDS = ["protocol", "questionnaire", "material", "chat", "spec", "plan", "other"] as const;

export const phaseSchema = z.object({
  id,
  name: z.string().min(1),
  start: day,
  end: day,
  status: z.enum(PHASE_STATUSES).default("planned"),
  description: text,
});

export const taskSchema = z.object({
  id,
  phaseId: id.optional(),
  name: z.string().min(1),
  start: day,
  end: day.describe("Same as start for a milestone"),
  milestone: z.boolean().default(false),
  status: z.enum(TASK_STATUSES).default("not_started"),
  progress: z.number().min(0).max(100).optional().describe("Percent done; omit to derive from status"),
  ownerIds: ids.describe("Stakeholder ids"),
  dependsOn: ids.describe("Task ids that finish first"),
  note: text,
});

export const areaSchema = z.object({
  id,
  code: z.string().min(1).max(12).describe('Short code shown on chips, e.g. "L2"'),
  name: z.string().min(1),
  group: z.string().default("").describe("Areas with the same group are shown together"),
});

export const stakeholderSchema = z.object({
  id,
  name: z.string().min(1),
  role: text,
  org: text.describe("Organisation or department"),
  group: z
    .string()
    .default("")
    .describe('How the register groups people, e.g. "Sponsor", "Key users", "Our team"'),
  location: text,
  influence: z.enum(LEVELS).default("medium"),
  interest: z.enum(LEVELS).default("medium"),
  attitude: z.enum(ATTITUDES).default("unknown"),
  ourTeam: z.boolean().default(false).describe("True for the delivery team, not the client"),
  note: text,
});

export const sourceSchema = z.object({
  id,
  title: z.string().min(1),
  kind: z.enum(SOURCE_KINDS).default("other"),
  date: day.optional(),
  path: z.string().optional().describe("Where the file lives, e.g. a workspace path"),
  url: z.string().url().optional().describe("Link that opens it"),
  meetingId: id.optional(),
});

export const meetingSchema = z.object({
  id,
  number: z.number().int().optional(),
  date: day,
  time: z.string().default("").describe('Local time as shown to the team, e.g. "14:00–15:00 MSK"'),
  title: z.string().min(1),
  agenda: text,
  stakeholderIds: ids,
  areaIds: ids,
  status: z.enum(MEETING_STATUSES).default("planned"),
  durationMin: z.number().int().positive().optional(),
  sourceIds: ids.describe("Protocol, questionnaire and other records of this meeting"),
  note: text,
});

export const deliverableSchema = z.object({
  id,
  name: z.string().min(1),
  phaseId: id.optional(),
  due: day.optional(),
  status: z.enum(DELIVERABLE_STATUSES).default("not_started"),
  ownerIds: ids,
  description: text,
  sourceIds: ids.describe("Sources this deliverable is built from"),
});

export const inputSchema = z.object({
  id,
  ref: z.string().default("").describe("The client's own register number"),
  name: z.string().min(1),
  fromIds: ids.describe("Stakeholders who provide it"),
  meetingId: id.optional().describe("Meeting where it was asked for"),
  due: day.optional(),
  status: z.enum(INPUT_STATUSES).default("requested"),
  sourceIds: ids.describe("What arrived, once it did"),
  note: text,
});

export const problemSchema = z.object({
  id,
  title: z.string().min(1),
  description: text,
  severity: z.enum(SEVERITIES).default("medium"),
  status: z.enum(PROBLEM_STATUSES).default("open"),
  areaIds: ids,
  stakeholderIds: ids.describe("Who raised it"),
  sourceIds: ids.describe("Where it is recorded"),
});

export const requirementSchema = z.object({
  id,
  title: z.string().min(1),
  description: text,
  priority: z.enum(PRIORITIES).default("tbd"),
  status: z.enum(REQUIREMENT_STATUSES).default("proposed"),
  areaIds: ids,
  problemIds: ids.describe("Problems it answers"),
  stakeholderIds: ids.describe("Who asked for it"),
  sourceIds: ids,
});

export const raidSchema = z.object({
  id,
  type: z.enum(RAID_TYPES),
  title: z.string().min(1),
  description: text,
  severity: z.enum(SEVERITIES).default("medium"),
  status: z.enum(RAID_STATUSES).default("open"),
  ownerIds: ids,
  due: day.optional(),
  areaIds: ids,
  stakeholderIds: ids.describe("People involved: the sides of a contradiction, who decides"),
  sourceIds: ids,
  resolution: text,
});

export const projectSchema = z.object({
  name: z.string().min(1),
  client: text,
  summary: text,
  locale: z.enum(LOCALES).default("en"),
  timezone: z.string().default("UTC").describe("IANA zone that decides what today is"),
  asOf: day.optional().describe("Date the data was last checked against its sources"),
  health: z
    .object({ rag: z.enum(RAG), note: text })
    .optional()
    .describe("The project lead's own call; omit to derive it from the data"),
  phases: z.array(phaseSchema).default([]),
  tasks: z.array(taskSchema).default([]),
  areas: z.array(areaSchema).default([]),
  stakeholders: z.array(stakeholderSchema).default([]),
  sources: z.array(sourceSchema).default([]),
  meetings: z.array(meetingSchema).default([]),
  deliverables: z.array(deliverableSchema).default([]),
  inputs: z.array(inputSchema).default([]),
  problems: z.array(problemSchema).default([]),
  requirements: z.array(requirementSchema).default([]),
  raid: z.array(raidSchema).default([]),
});

export type Project = z.infer<typeof projectSchema>;
export type ProjectInput = z.input<typeof projectSchema>;
export type Phase = z.infer<typeof phaseSchema>;
export type Task = z.infer<typeof taskSchema>;
export type Area = z.infer<typeof areaSchema>;
export type Stakeholder = z.infer<typeof stakeholderSchema>;
export type Source = z.infer<typeof sourceSchema>;
export type Meeting = z.infer<typeof meetingSchema>;
export type Deliverable = z.infer<typeof deliverableSchema>;
export type Input = z.infer<typeof inputSchema>;
export type Problem = z.infer<typeof problemSchema>;
export type Requirement = z.infer<typeof requirementSchema>;
export type Raid = z.infer<typeof raidSchema>;
export type Rag = (typeof RAG)[number];

/** The lists of a project, by the name tools use for them. */
export const COLLECTIONS = {
  phases: phaseSchema,
  tasks: taskSchema,
  areas: areaSchema,
  stakeholders: stakeholderSchema,
  sources: sourceSchema,
  meetings: meetingSchema,
  deliverables: deliverableSchema,
  inputs: inputSchema,
  problems: problemSchema,
  requirements: requirementSchema,
  raid: raidSchema,
} as const;
export type Collection = keyof typeof COLLECTIONS;
export const COLLECTION_NAMES = Object.keys(COLLECTIONS) as Collection[];

/** Which collection each reference field points into. */
const REFS: Record<Collection, Record<string, Collection>> = {
  phases: {},
  tasks: { phaseId: "phases", ownerIds: "stakeholders", dependsOn: "tasks" },
  areas: {},
  stakeholders: {},
  sources: { meetingId: "meetings" },
  meetings: { stakeholderIds: "stakeholders", areaIds: "areas", sourceIds: "sources" },
  deliverables: { phaseId: "phases", ownerIds: "stakeholders", sourceIds: "sources" },
  inputs: { fromIds: "stakeholders", meetingId: "meetings", sourceIds: "sources" },
  problems: { areaIds: "areas", stakeholderIds: "stakeholders", sourceIds: "sources" },
  requirements: { areaIds: "areas", problemIds: "problems", stakeholderIds: "stakeholders", sourceIds: "sources" },
  raid: { ownerIds: "stakeholders", areaIds: "areas", stakeholderIds: "stakeholders", sourceIds: "sources" },
};

export type Ref = { from: Collection; fromId: string; field: string; to: Collection; toId: string };

/** Every link in the project, one entry per referenced id. */
export function refsOf(project: Project): Ref[] {
  const refs: Ref[] = [];
  for (const from of COLLECTION_NAMES) {
    for (const item of project[from] as Record<string, unknown>[]) {
      for (const [field, to] of Object.entries(REFS[from])) {
        const value = item[field];
        const targets = Array.isArray(value) ? value : typeof value === "string" ? [value] : [];
        for (const toId of targets) refs.push({ from, fromId: item.id as string, field, to, toId });
      }
    }
  }
  return refs;
}

/** Problems that make the dataset unusable: duplicate ids, dangling links, dates out of order. Empty when valid. */
export function validate(project: Project): string[] {
  const errors: string[] = [];
  const known = new Map<Collection, Set<string>>();
  for (const name of COLLECTION_NAMES) {
    const seen = new Set<string>();
    for (const item of project[name] as { id: string }[]) {
      if (seen.has(item.id)) errors.push(`${name}: id "${item.id}" is used twice`);
      seen.add(item.id);
    }
    known.set(name, seen);
  }
  for (const ref of refsOf(project)) {
    if (!known.get(ref.to)!.has(ref.toId)) {
      errors.push(`${ref.from} "${ref.fromId}".${ref.field}: no ${ref.to} with id "${ref.toId}"`);
    }
  }
  for (const item of [...project.phases, ...project.tasks]) {
    if (item.end < item.start) errors.push(`"${item.id}" ends (${item.end}) before it starts (${item.start})`);
  }
  return errors;
}
