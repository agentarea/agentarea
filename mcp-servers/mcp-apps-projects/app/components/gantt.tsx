import { addDays, daysBetween } from "@shared/health";
import type { Deliverable, Input, Meeting, Phase, Task } from "@shared/model";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kit/ui/tooltip";
import { cn } from "@kit/lib/utils";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { shortDate, useBoard } from "@/lib/board";

const LABEL_W = 232;
const ROW_H = 30;
const MIN_DAY_W = 22;

export const STATUS_COLOR: Record<string, string> = {
  planned: "var(--subtle-foreground)",
  not_started: "var(--subtle-foreground)",
  active: "var(--info)",
  in_progress: "var(--info)",
  done: "var(--success)",
  at_risk: "var(--warning)",
  blocked: "var(--danger)",
};

export function meetingState(m: Meeting, today: string): "documented" | "held" | "unconfirmed" | "planned" | "off" {
  if (m.status === "moved" || m.status === "cancelled") return "off";
  if (m.status === "documented") return "documented";
  if (m.status === "held") return "held";
  return m.date < today ? "unconfirmed" : "planned";
}

export const MEETING_COLOR: Record<ReturnType<typeof meetingState>, string> = {
  documented: "var(--success)",
  held: "var(--info)",
  unconfirmed: "var(--warning)",
  planned: "transparent",
  off: "var(--border)",
};

const progressOf = (task: Task) =>
  task.progress ?? (task.status === "done" ? 100 : task.status === "not_started" ? 0 : task.end < task.start ? 0 : 40);

type Row =
  | { kind: "phase"; phase: Phase }
  | { kind: "task"; task: Task; nested: boolean }
  | { kind: "lane"; lane: "meetings" | "deliverables" | "inputs" };

export function Gantt({
  phases,
  tasks,
  meetings = [],
  deliverables = [],
  inputs = [],
  lanes = true,
  compact = false,
}: {
  phases: Phase[];
  tasks: Task[];
  meetings?: Meeting[];
  deliverables?: Deliverable[];
  inputs?: Input[];
  lanes?: boolean;
  compact?: boolean;
}) {
  const { health, t, locale, select } = useBoard();
  const today = health.today;
  const outer = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(900);

  useEffect(() => {
    const el = outer.current;
    if (!el) return;
    const observer = new ResizeObserver(([entry]) => setWidth(entry.contentRect.width));
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  const { from, days } = useMemo(() => {
    const dates = [
      ...phases.flatMap((p) => [p.start, p.end]),
      ...tasks.flatMap((x) => [x.start, x.end]),
      ...(lanes ? meetings.map((m) => m.date) : []),
      ...(lanes ? deliverables.flatMap((d) => (d.due ? [d.due] : [])) : []),
      today,
    ].sort();
    const start = addDays(dates[0], -1);
    const end = addDays(dates[dates.length - 1], 2);
    return { from: start, days: daysBetween(start, end) + 1 };
  }, [phases, tasks, meetings, deliverables, lanes, today]);

  const dayW = Math.max(MIN_DAY_W, Math.floor((width - LABEL_W) / days));
  const x = (date: string) => daysBetween(from, date) * dayW;
  const dates = useMemo(() => Array.from({ length: days }, (_, i) => addDays(from, i)), [from, days]);

  const rows: Row[] = [];
  for (const phase of phases) {
    rows.push({ kind: "phase", phase });
    if (!compact) {
      for (const task of tasks.filter((x) => x.phaseId === phase.id)) rows.push({ kind: "task", task, nested: true });
    } else {
      for (const task of tasks.filter((x) => x.phaseId === phase.id && x.milestone)) rows.push({ kind: "task", task, nested: true });
    }
  }
  for (const task of tasks.filter((x) => !x.phaseId || !phases.some((p) => p.id === x.phaseId))) {
    if (!compact || task.milestone) rows.push({ kind: "task", task, nested: false });
  }
  if (lanes) {
    if (meetings.length) rows.push({ kind: "lane", lane: "meetings" });
    if (deliverables.some((d) => d.due)) rows.push({ kind: "lane", lane: "deliverables" });
    if (inputs.some((i) => i.due)) rows.push({ kind: "lane", lane: "inputs" });
  }

  const months = useMemo(() => {
    const out: { label: string; start: number; span: number }[] = [];
    dates.forEach((d, i) => {
      const label = new Date(`${d}T00:00:00Z`).toLocaleDateString(locale, { month: "long", year: "numeric", timeZone: "UTC" });
      const last = out[out.length - 1];
      if (last && last.label === label) last.span += 1;
      else out.push({ label, start: i, span: 1 });
    });
    return out;
  }, [dates, locale]);

  const timelineW = days * dayW;
  const laneHeight = (row: Row) => (row.kind === "lane" && row.lane === "meetings" ? 40 : ROW_H);
  const bodyH = rows.reduce((sum, r) => sum + laneHeight(r), 0);

  const label = (row: Row): ReactNode => {
    if (row.kind === "phase") return <span className="truncate text-[13px] font-semibold">{row.phase.name}</span>;
    if (row.kind === "task") {
      return (
        <span className={cn("text-muted-foreground truncate text-xs", row.nested && "pl-3", row.task.milestone && "text-foreground font-medium")}>
          {row.task.milestone ? "◆ " : ""}
          {row.task.name}
        </span>
      );
    }
    const names = { meetings: t.gantt.meetingsLane, deliverables: t.gantt.deliverablesLane, inputs: t.gantt.inputsLane };
    return <span className="text-muted-foreground truncate text-[11px] font-medium tracking-wide uppercase">{names[row.lane]}</span>;
  };

  const bar = (row: Row): ReactNode => {
    if (row.kind === "phase") {
      const { phase } = row;
      const color = STATUS_COLOR[phase.status];
      return (
        <Tip label={`${phase.name} · ${shortDate(phase.start, locale)} – ${shortDate(phase.end, locale)} · ${t.status_[phase.status]}`}>
          <button
            type="button"
            onClick={() => select({ collection: "phases", id: phase.id })}
            className="absolute top-[7px] h-4 cursor-pointer rounded-[5px] border"
            style={{
              left: x(phase.start),
              width: Math.max(dayW, (daysBetween(phase.start, phase.end) + 1) * dayW),
              background: `color-mix(in srgb, ${color} 22%, transparent)`,
              borderColor: `color-mix(in srgb, ${color} 55%, transparent)`,
            }}
          />
        </Tip>
      );
    }
    if (row.kind === "task") {
      const { task } = row;
      const color = task.status !== "done" && task.end < today ? "var(--danger)" : STATUS_COLOR[task.status];
      if (task.milestone) {
        return (
          <Tip label={`${task.name} · ${shortDate(task.start, locale)} · ${t.status_[task.status]}`}>
            <button
              type="button"
              onClick={() => select({ collection: "tasks", id: task.id })}
              className="absolute top-[8px] size-3.5 rotate-45 cursor-pointer rounded-[2px] border-2"
              style={{ left: x(task.start) + dayW / 2 - 7, borderColor: color, background: task.status === "done" ? color : "var(--background)" }}
            />
          </Tip>
        );
      }
      const w = Math.max(dayW - 4, (daysBetween(task.start, task.end) + 1) * dayW - 4);
      return (
        <Tip label={`${task.name} · ${shortDate(task.start, locale)} – ${shortDate(task.end, locale)} · ${t.status_[task.status]} · ${progressOf(task)}%`}>
          <button
            type="button"
            onClick={() => select({ collection: "tasks", id: task.id })}
            className="absolute top-[9px] h-3 cursor-pointer overflow-hidden rounded-full"
            style={{ left: x(task.start) + 2, width: w, background: `color-mix(in srgb, ${color} 25%, transparent)` }}
          >
            <span className="block h-full rounded-full" style={{ width: `${progressOf(task)}%`, background: color }} />
          </button>
        </Tip>
      );
    }
    if (row.lane === "meetings") {
      const byDay = new Map<string, Meeting[]>();
      for (const m of meetings) byDay.set(m.date, [...(byDay.get(m.date) ?? []), m]);
      return [...byDay].map(([date, list]) => (
        <div key={date} className="absolute top-[4px] flex flex-col items-center gap-[2px]" style={{ left: x(date), width: dayW }}>
          {list.slice(0, 5).map((m) => {
            const state = meetingState(m, today);
            return (
              <Tip key={m.id} label={`${shortDate(m.date, locale)} ${m.time} · ${m.title} · ${state === "planned" ? t.gantt.planned : state === "unconfirmed" ? t.gantt.unconfirmed : state === "held" ? t.gantt.noProtocol : t.status_[m.status]}`}>
                <button
                  type="button"
                  onClick={() => select({ collection: "meetings", id: m.id })}
                  className="size-[6px] cursor-pointer rounded-full border"
                  style={{
                    background: MEETING_COLOR[state],
                    borderColor: state === "planned" ? "var(--muted-foreground)" : MEETING_COLOR[state],
                  }}
                />
              </Tip>
            );
          })}
        </div>
      ));
    }
    if (row.lane === "deliverables") {
      return deliverables
        .filter((d) => d.due)
        .map((d) => {
          const late = d.status !== "accepted" && d.due! < today;
          const color = d.status === "accepted" ? "var(--success)" : late ? "var(--danger)" : d.status === "review" ? "var(--info)" : "var(--complete)";
          return (
            <Tip key={d.id} label={`${d.name} · ${shortDate(d.due!, locale)} · ${t.status_[d.status]}`}>
              <button
                type="button"
                onClick={() => select({ collection: "deliverables", id: d.id })}
                className="absolute top-[9px] size-3 rotate-45 cursor-pointer rounded-[2px]"
                style={{ left: x(d.due!) + dayW / 2 - 6, background: color }}
              />
            </Tip>
          );
        });
    }
    const byDue = new Map<string, Input[]>();
    for (const i of inputs) if (i.due && i.status !== "not_needed") byDue.set(i.due, [...(byDue.get(i.due) ?? []), i]);
    return [...byDue].map(([due, list]) => {
      const open = list.filter((i) => i.status !== "received");
      const color = !open.length ? "var(--success)" : due < today ? "var(--danger)" : "var(--warning)";
      return (
        <Tip key={due} label={`${shortDate(due, locale)} · ${open.length} ${t.gantt.outstanding} / ${list.length}`}>
          <span
            className="tabular absolute top-[6px] flex h-[18px] min-w-[18px] items-center justify-center rounded-full px-1 text-[10px] font-semibold text-white"
            style={{ left: x(due) + dayW / 2 - 9, background: color }}
          >
            {open.length || "✓"}
          </span>
        </Tip>
      );
    });
  };

  return (
    <div ref={outer} className="bg-card overflow-hidden rounded-lg border">
      <div className="overflow-x-auto">
        <div style={{ width: LABEL_W + timelineW }} className="relative">
          <div className="bg-muted/50 sticky top-0 z-10 flex border-b">
            <div className="bg-muted/50 sticky left-0 z-20 shrink-0 border-r" style={{ width: LABEL_W }} />
            <div className="relative" style={{ width: timelineW }}>
              <div className="flex h-6 border-b">
                {months.map((m) => (
                  <div key={m.label + m.start} className="text-muted-foreground truncate border-r px-2 text-[11px] leading-6 font-medium capitalize" style={{ width: m.span * dayW }}>
                    {m.label}
                  </div>
                ))}
              </div>
              <div className="flex h-7">
                {dates.map((d) => {
                  const date = new Date(`${d}T00:00:00Z`);
                  const weekend = date.getUTCDay() === 0 || date.getUTCDay() === 6;
                  return (
                    <div
                      key={d}
                      className={cn(
                        "tabular flex shrink-0 flex-col items-center justify-center text-[10px] leading-[11px]",
                        weekend ? "text-subtle-foreground" : "text-muted-foreground",
                        d === today && "text-danger font-semibold",
                      )}
                      style={{ width: dayW }}
                    >
                      <span>{date.getUTCDate()}</span>
                      {dayW >= 26 && <span className="text-[9px] opacity-70">{date.toLocaleDateString(locale, { weekday: "narrow", timeZone: "UTC" })}</span>}
                    </div>
                  );
                })}
              </div>
            </div>
          </div>

          <div className="relative flex">
            <div className="bg-card sticky left-0 z-10 shrink-0 border-r" style={{ width: LABEL_W }}>
              {rows.map((row, i) => (
                <div
                  key={i}
                  className={cn("flex items-center px-3", row.kind === "lane" && i > 0 && rows[i - 1].kind !== "lane" && "border-t-2", row.kind === "phase" && i > 0 && "border-t")}
                  style={{ height: laneHeight(row) }}
                >
                  {label(row)}
                </div>
              ))}
            </div>
            <div className="relative" style={{ width: timelineW, height: bodyH }}>
              {dates.map((d, i) => {
                const day = new Date(`${d}T00:00:00Z`).getUTCDay();
                return day === 0 || day === 6 ? (
                  <div key={d} className="bg-muted/60 absolute top-0 bottom-0" style={{ left: i * dayW, width: dayW }} />
                ) : null;
              })}
              <div className="bg-danger/80 absolute top-0 bottom-0 z-[5] w-px" style={{ left: x(today) + dayW / 2 }} />
              {rows.reduce<{ top: number; nodes: ReactNode[] }>(
                (acc, row, i) => {
                  acc.nodes.push(
                    <div
                      key={i}
                      className={cn("absolute right-0 left-0", row.kind === "lane" && i > 0 && rows[i - 1].kind !== "lane" && "border-t-2", row.kind === "phase" && i > 0 && "border-t")}
                      style={{ top: acc.top, height: laneHeight(row) }}
                    >
                      {bar(row)}
                    </div>,
                  );
                  acc.top += laneHeight(row);
                  return acc;
                },
                { top: 0, nodes: [] },
              ).nodes}
            </div>
          </div>
        </div>
      </div>
      {lanes && <Legend />}
    </div>
  );
}

export function Legend() {
  const { t } = useBoard();
  const item = (swatch: ReactNode, text: string) => (
    <span className="inline-flex items-center gap-1.5">
      {swatch}
      {text}
    </span>
  );
  const dot = (bg: string, border = bg) => <span className="size-2 rounded-full border" style={{ background: bg, borderColor: border }} />;
  return (
    <div className="text-muted-foreground flex flex-wrap items-center gap-x-4 gap-y-1 border-t px-3 py-2 text-[11px]">
      {item(dot("var(--success)"), t.status_.documented)}
      {item(dot("var(--info)"), t.gantt.noProtocol)}
      {item(dot("var(--warning)"), t.gantt.unconfirmed)}
      {item(dot("transparent", "var(--muted-foreground)"), t.gantt.planned)}
      {item(<span className="size-2 rotate-45 rounded-[1px]" style={{ background: "var(--complete)" }} />, t.gantt.deliverablesLane)}
      {item(<span className="bg-danger h-2.5 w-px" />, t.today)}
    </div>
  );
}

function Tip({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>{children}</TooltipTrigger>
      <TooltipContent className="max-w-xs">{label}</TooltipContent>
    </Tooltip>
  );
}
