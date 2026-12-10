import { addDays, daysBetween } from "./health.ts";
import type { Deliverable, Input, Meeting, Phase, Project, Task } from "./model.ts";

export type CalendarDay = {
  phases: Phase[];
  milestones: Task[];
  meetings: Meeting[];
  deliverables: Deliverable[];
  inputs: Input[];
};

/** Weeks, Monday first, of ISO dates covering `month` ("YYYY-MM"), padded with the neighbouring months' days. */
export function monthGrid(month: string): string[][] {
  const first = `${month}-01`;
  const weekday = (new Date(`${first}T00:00:00Z`).getUTCDay() + 6) % 7;
  const next = new Date(`${first}T00:00:00Z`);
  next.setUTCMonth(next.getUTCMonth() + 1);
  const length = daysBetween(first, next.toISOString().slice(0, 10));
  const weeks = Math.ceil((weekday + length) / 7);
  const start = addDays(first, -weekday);
  return Array.from({ length: weeks }, (_, w) => Array.from({ length: 7 }, (_, d) => addDays(start, w * 7 + d)));
}

/** What happens on each day from `from` to `to`, both included. */
export function calendarDays(project: Project, from: string, to: string): Map<string, CalendarDay> {
  const days = new Map<string, CalendarDay>();
  for (let i = 0, n = daysBetween(from, to); i <= n; i++) {
    days.set(addDays(from, i), { phases: [], milestones: [], meetings: [], deliverables: [], inputs: [] });
  }
  for (const phase of project.phases) {
    for (let d = phase.start < from ? from : phase.start; d <= phase.end && d <= to; d = addDays(d, 1)) days.get(d)?.phases.push(phase);
  }
  for (const task of project.tasks) if (task.milestone) days.get(task.start)?.milestones.push(task);
  for (const meeting of project.meetings) days.get(meeting.date)?.meetings.push(meeting);
  for (const day of days.values()) day.meetings.sort((a, b) => a.time.localeCompare(b.time) || (a.number ?? 0) - (b.number ?? 0));
  for (const deliverable of project.deliverables) if (deliverable.due) days.get(deliverable.due)?.deliverables.push(deliverable);
  for (const input of project.inputs) {
    if (input.due && input.status !== "received" && input.status !== "not_needed") days.get(input.due)?.inputs.push(input);
  }
  return days;
}

/** The month ("YYYY-MM") the calendar opens on. */
export function initialMonth(_project: Project, today: string): string {
  return today.slice(0, 7);
}

export function shiftMonth(month: string, by: number): string {
  const d = new Date(`${month}-01T00:00:00Z`);
  d.setUTCMonth(d.getUTCMonth() + by);
  return d.toISOString().slice(0, 7);
}
