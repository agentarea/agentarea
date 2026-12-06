import type { Project, Rag } from "./model.ts";

/** Today's date in `timeZone`, YYYY-MM-DD. */
export function todayIn(timeZone: string, now = new Date()): string {
  try {
    return new Intl.DateTimeFormat("en-CA", { timeZone, year: "numeric", month: "2-digit", day: "2-digit" }).format(now);
  } catch {
    return now.toISOString().slice(0, 10);
  }
}

export function addDays(date: string, days: number): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

export function daysBetween(from: string, to: string): number {
  return Math.round((Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / 86_400_000);
}

export const STREAMS = ["schedule", "meetings", "inputs", "deliverables", "decisions", "risks"] as const;
export type StreamKey = (typeof STREAMS)[number];

/** One line of the health summary: its color and the counts that decided it. */
export type Stream = { key: StreamKey; rag: Rag; counts: Record<string, number> };

export type Metrics = {
  meetings: { total: number; due: number; held: number; documented: number; unconfirmed: number; upcoming: number };
  inputs: { total: number; received: number; partial: number; outstanding: number; overdue: number };
  deliverables: { total: number; accepted: number; inReview: number; overdue: number };
  problems: { total: number; open: number; critical: number; high: number; withoutRequirement: number };
  requirements: { total: number; agreed: number; disputed: number; withoutSource: number };
  raid: { risks: number; decisions: number; questions: number; contradictions: number; overdue: number };
  stakeholders: { total: number; interviewed: number; planned: number };
  tasks: { total: number; done: number; overdue: number; atRisk: number };
  nextMilestone: { id: string; name: string; date: string; inDays: number } | null;
};

export type Health = { today: string; rag: Rag; derivedRag: Rag; streams: Stream[]; metrics: Metrics };

const worst = (rags: Rag[]): Rag => (rags.includes("red") ? "red" : rags.includes("amber") ? "amber" : "green");
const HELD = new Set(["held", "documented"]);
const OFF = new Set(["moved", "cancelled"]);

/**
 * The project's health as of `today`. Each stream's color follows a fixed rule
 * over its counts, so anyone can check why it is amber; the lead's own call in
 * `project.health` overrides only the overall color.
 */
export function assess(project: Project, today: string): Health {
  const { meetings, inputs, deliverables, problems, requirements, raid, tasks, stakeholders } = project;

  const active = meetings.filter((m) => !OFF.has(m.status));
  const due = active.filter((m) => m.date < today);
  const held = active.filter((m) => HELD.has(m.status));
  const documented = active.filter((m) => m.status === "documented");
  const unconfirmed = due.filter((m) => !HELD.has(m.status));
  const pendingProtocol = held.filter((m) => m.status === "held");
  const upcoming = active.filter((m) => m.date >= today && !HELD.has(m.status));

  const liveInputs = inputs.filter((i) => i.status !== "not_needed");
  const received = liveInputs.filter((i) => i.status === "received");
  const partial = liveInputs.filter((i) => i.status === "partial");
  const outstanding = liveInputs.filter((i) => i.status !== "received");
  const inputsOverdue = outstanding.filter((i) => i.due !== undefined && i.due < today);

  const accepted = deliverables.filter((d) => d.status === "accepted");
  const inReview = deliverables.filter((d) => d.status === "review");
  const deliverablesOverdue = deliverables.filter((d) => d.status !== "accepted" && d.due !== undefined && d.due < today);
  const deliverablesSoon = deliverables.filter(
    (d) => d.status !== "accepted" && d.status !== "review" && d.due !== undefined && d.due >= today && d.due <= addDays(today, 3),
  );

  const answered = new Set(requirements.flatMap((r) => r.problemIds));
  const openProblems = problems.filter((p) => p.status === "open" || p.status === "confirmed");

  const openRaid = raid.filter((r) => r.status === "open");
  const pending = openRaid.filter((r) => r.type === "decision" || r.type === "question" || r.type === "contradiction");
  const raidOverdue = pending.filter((r) => r.due !== undefined && r.due < today);
  const raidSoon = pending.filter((r) => r.due !== undefined && r.due >= today && r.due <= addDays(today, 7));
  const openRisks = openRaid.filter((r) => r.type === "risk" || r.type === "issue");

  const tasksDone = tasks.filter((t) => t.status === "done");
  const tasksOverdue = tasks.filter((t) => t.status !== "done" && t.end < today);
  const tasksAtRisk = tasks.filter((t) => t.status === "at_risk");
  const tasksBlocked = tasks.filter((t) => t.status === "blocked");

  const interviewed = new Set(held.flatMap((m) => m.stakeholderIds));
  const planned = new Set(upcoming.flatMap((m) => m.stakeholderIds).filter((s) => !interviewed.has(s)));

  const milestone = tasks
    .filter((t) => t.milestone && t.status !== "done" && t.start >= today)
    .toSorted((a, b) => a.start.localeCompare(b.start))[0];

  const share = (part: number, whole: number) => (whole ? part / whole : 0);
  const streams: Stream[] = [
    {
      key: "schedule",
      rag:
        tasksBlocked.length || tasksOverdue.some((t) => t.milestone)
          ? "red"
          : tasksOverdue.length || tasksAtRisk.length
            ? "amber"
            : "green",
      counts: { overdue: tasksOverdue.length, atRisk: tasksAtRisk.length, blocked: tasksBlocked.length },
    },
    {
      key: "meetings",
      rag:
        share(unconfirmed.length, due.length) > 0.25
          ? "red"
          : unconfirmed.length || pendingProtocol.length
            ? "amber"
            : "green",
      counts: {
        due: due.length,
        held: held.length,
        unconfirmed: unconfirmed.length,
        pendingProtocol: pendingProtocol.length,
        total: active.length,
      },
    },
    {
      key: "inputs",
      rag: share(inputsOverdue.length, liveInputs.length) > 0.3 ? "red" : inputsOverdue.length ? "amber" : "green",
      counts: { overdue: inputsOverdue.length, received: received.length, total: liveInputs.length },
    },
    {
      key: "deliverables",
      rag: deliverablesOverdue.length ? "red" : deliverablesSoon.length ? "amber" : "green",
      counts: { overdue: deliverablesOverdue.length, soon: deliverablesSoon.length, total: deliverables.length },
    },
    {
      key: "decisions",
      rag: raidOverdue.length ? "red" : raidSoon.length ? "amber" : "green",
      counts: { open: pending.length, overdue: raidOverdue.length, soon: raidSoon.length },
    },
    {
      key: "risks",
      rag: openRisks.some((r) => r.severity === "critical")
        ? "red"
        : openRisks.some((r) => r.severity === "high")
          ? "amber"
          : "green",
      counts: {
        open: openRisks.length,
        critical: openRisks.filter((r) => r.severity === "critical").length,
        high: openRisks.filter((r) => r.severity === "high").length,
      },
    },
  ];
  const derivedRag = worst(streams.map((s) => s.rag));

  return {
    today,
    rag: project.health?.rag ?? derivedRag,
    derivedRag,
    streams,
    metrics: {
      meetings: {
        total: active.length,
        due: due.length,
        held: held.length,
        documented: documented.length,
        unconfirmed: unconfirmed.length,
        upcoming: upcoming.length,
      },
      inputs: {
        total: liveInputs.length,
        received: received.length,
        partial: partial.length,
        outstanding: outstanding.length,
        overdue: inputsOverdue.length,
      },
      deliverables: {
        total: deliverables.length,
        accepted: accepted.length,
        inReview: inReview.length,
        overdue: deliverablesOverdue.length,
      },
      problems: {
        total: problems.length,
        open: openProblems.length,
        critical: openProblems.filter((p) => p.severity === "critical").length,
        high: openProblems.filter((p) => p.severity === "high").length,
        withoutRequirement: openProblems.filter((p) => !answered.has(p.id)).length,
      },
      requirements: {
        total: requirements.length,
        agreed: requirements.filter((r) => r.status === "agreed").length,
        disputed: requirements.filter((r) => r.status === "disputed").length,
        withoutSource: requirements.filter((r) => r.sourceIds.length === 0).length,
      },
      raid: {
        risks: openRisks.length,
        decisions: openRaid.filter((r) => r.type === "decision").length,
        questions: openRaid.filter((r) => r.type === "question").length,
        contradictions: openRaid.filter((r) => r.type === "contradiction").length,
        overdue: raidOverdue.length,
      },
      stakeholders: {
        total: stakeholders.filter((s) => !s.ourTeam).length,
        interviewed: [...interviewed].filter((s) => !stakeholders.find((x) => x.id === s)?.ourTeam).length,
        planned: [...planned].filter((s) => !stakeholders.find((x) => x.id === s)?.ourTeam).length,
      },
      tasks: { total: tasks.length, done: tasksDone.length, overdue: tasksOverdue.length, atRisk: tasksAtRisk.length },
      nextMilestone: milestone
        ? { id: milestone.id, name: milestone.name, date: milestone.start, inDays: daysBetween(today, milestone.start) }
        : null,
    },
  };
}

/** What the view receives: the project as stored and its health today. */
export type Snapshot = {
  empty: boolean;
  project: Project;
  health: Health;
  updatedAt: string | null;
  tab: string | null;
};
