import { calendarDays, initialMonth, monthGrid, shiftMonth, type CalendarDay } from "@shared/calendar";
import type { Meeting, Phase } from "@shared/model";
import { Button } from "@kit/ui/button";
import { cn } from "@kit/lib/utils";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { useMemo, useState, type ReactNode } from "react";
import { dayDate, shortDate, useBoard } from "@/lib/board";
import { Card, Empty, ItemLink, StatusChip } from "./bits";
import { Legend, MEETING_COLOR, meetingState, STATUS_COLOR } from "./gantt";

const MAX_MEETINGS = 3;

export function CalendarTab() {
  const { project, health, t, locale } = useBoard();
  const today = health.today;
  const [month, setMonth] = useState(() => initialMonth(project, today));
  const [selected, setSelected] = useState<string | null>(today);
  const weeks = useMemo(() => monthGrid(month), [month]);
  const days = useMemo(() => calendarDays(project, weeks[0][0], weeks[weeks.length - 1][6]), [project, weeks]);
  const title = new Date(`${month}-01T00:00:00Z`).toLocaleDateString(locale, { month: "long", year: "numeric", timeZone: "UTC" });
  const weekdays = weeks[0].map((d) => new Date(`${d}T00:00:00Z`).toLocaleDateString(locale, { weekday: "short", timeZone: "UTC" }));

  return (
    <div className="flex flex-col gap-4">
      <Card className="@container overflow-hidden">
        <div className="flex items-center justify-between gap-2 border-b px-3 py-2">
          <h2 className="text-sm font-semibold capitalize">{title}</h2>
          <div className="flex items-center gap-1">
            <Button variant="outline" size="icon" className="size-7" aria-label={t.calendar.prev} onClick={() => setMonth(shiftMonth(month, -1))}>
              <ChevronLeft />
            </Button>
            <Button
              variant="outline"
              size="xs"
              onClick={() => {
                setMonth(initialMonth(project, today));
                setSelected(today);
              }}
            >
              {t.calendar.today}
            </Button>
            <Button variant="outline" size="icon" className="size-7" aria-label={t.calendar.next} onClick={() => setMonth(shiftMonth(month, 1))}>
              <ChevronRight />
            </Button>
          </div>
        </div>
        <div className="bg-muted/50 grid grid-cols-7 border-b">
          {weekdays.map((name, i) => (
            <div key={name} className={cn("text-muted-foreground px-1 py-1 text-center text-[11px] font-medium capitalize @2xl:px-2 @2xl:text-left", i >= 5 && "text-subtle-foreground")}>
              {name}
            </div>
          ))}
        </div>
        {weeks.map((week) => (
          <Week key={week[0]} week={week} month={month} days={days} selected={selected} onSelect={setSelected} />
        ))}
        <Legend />
      </Card>
      {selected && days.has(selected) ? <DayPanel date={selected} day={days.get(selected)!} /> : null}
    </div>
  );
}

function Week({
  week,
  month,
  days,
  selected,
  onSelect,
}: {
  week: string[];
  month: string;
  days: Map<string, CalendarDay>;
  selected: string | null;
  onSelect: (date: string) => void;
}) {
  const { health, t } = useBoard();
  const slots = useMemo(() => {
    const seen = new Map<string, Phase>();
    for (const date of week) for (const phase of days.get(date)?.phases ?? []) seen.set(phase.id, phase);
    return [...seen.values()];
  }, [week, days]);

  return (
    <div className="grid grid-cols-7 border-b last:border-b-0">
      {week.map((date, i) => {
        const day = days.get(date)!;
        const isToday = date === health.today;
        const outside = !date.startsWith(month);
        const meetings = day.meetings.slice(0, MAX_MEETINGS);
        const extra = day.meetings.length - meetings.length;
        return (
          <div
            key={date}
            role="button"
            tabIndex={0}
            aria-pressed={selected === date}
            onClick={() => onSelect(date)}
            onKeyDown={(event) => {
              if (event.key === "Enter" || event.key === " ") {
                event.preventDefault();
                onSelect(date);
              }
            }}
            className={cn(
              "relative flex min-h-16 min-w-0 cursor-pointer flex-col gap-1 border-r pb-1 outline-none last:border-r-0 focus-visible:ring-2 focus-visible:ring-inset @2xl:min-h-28",
              i >= 5 && "bg-muted/60",
              outside && "opacity-50",
              selected === date && "bg-accent",
              isToday && "shadow-[inset_0_2px_0_var(--danger)]",
            )}
          >
            <span className={cn("tabular px-1 pt-1 text-[11px] leading-none @2xl:px-2", isToday ? "text-danger font-semibold" : "text-muted-foreground")}>
              {Number(date.slice(8))}
            </span>
            {slots.length > 0 && (
              <div className="flex flex-col gap-[2px]">
                {slots.map((phase) => {
                  const active = day.phases.some((p) => p.id === phase.id);
                  if (!active) return <div key={phase.id} className="h-3.5" />;
                  const color = STATUS_COLOR[phase.status];
                  const first = date === phase.start || i === 0;
                  return (
                    <div
                      key={phase.id}
                      className={cn("h-3.5 overflow-hidden border-y text-[10px] leading-[13px] font-medium whitespace-nowrap", date === phase.start && "ml-1 rounded-l-[4px] border-l", date === phase.end && "mr-1 rounded-r-[4px] border-r")}
                      style={{
                        background: `color-mix(in srgb, ${color} 22%, transparent)`,
                        borderColor: `color-mix(in srgb, ${color} 55%, transparent)`,
                      }}
                      title={phase.name}
                    >
                      {first && <span className="hidden px-1 @2xl:inline">{phase.name}</span>}
                    </div>
                  );
                })}
              </div>
            )}
            <div className="flex min-w-0 flex-col gap-0.5 px-1 @2xl:px-2">
              {day.milestones.map((m) => (
                <div key={m.id} className="flex min-w-0 items-center gap-1 text-[11px] font-medium">
                  <span className="size-2 shrink-0 rotate-45 rounded-[1px]" style={{ background: STATUS_COLOR[m.status] }} />
                  <span className="hidden truncate @2xl:inline">{m.name}</span>
                </div>
              ))}
              <div className="flex flex-wrap gap-[3px] @2xl:hidden">
                {day.meetings.map((m) => (
                  <MeetingDot key={m.id} meeting={m} />
                ))}
              </div>
              <div className="hidden flex-col gap-0.5 @2xl:flex">
                {meetings.map((m) => (
                  <div key={m.id} className="flex min-w-0 items-center gap-1 text-[11px] leading-4" title={`${m.time} ${m.title}`}>
                    <MeetingDot meeting={m} />
                    <span className="text-muted-foreground tabular shrink-0">{m.time.slice(0, 5)}</span>
                    <span className="truncate">{m.title}</span>
                  </div>
                ))}
                {extra > 0 && (
                  <span className="text-muted-foreground text-[10.5px]">
                    +{extra} {t.calendar.more}
                  </span>
                )}
              </div>
              {(day.deliverables.length > 0 || day.inputs.length > 0) && (
                <div className="flex flex-wrap items-center gap-1 text-[10.5px]">
                  {day.deliverables.length > 0 && (
                    <span className="inline-flex items-center gap-1" title={t.calendar.deliverables}>
                      <span className="size-2 rotate-45 rounded-[1px]" style={{ background: "var(--complete)" }} />
                      <span className="tabular">{day.deliverables.length}</span>
                    </span>
                  )}
                  {day.inputs.length > 0 && (
                    <span
                      className="tabular rounded-full px-1 text-[10px] font-semibold text-white"
                      style={{ background: date < health.today ? "var(--danger)" : "var(--warning)" }}
                      title={t.calendar.inputs}
                    >
                      {day.inputs.length}
                    </span>
                  )}
                </div>
              )}
            </div>
          </div>
        );
      })}
    </div>
  );
}

function MeetingDot({ meeting }: { meeting: Meeting }) {
  const { health } = useBoard();
  const state = meetingState(meeting, health.today);
  return (
    <span
      className="size-[6px] shrink-0 rounded-full border"
      style={{ background: MEETING_COLOR[state], borderColor: state === "planned" ? "var(--muted-foreground)" : MEETING_COLOR[state] }}
    />
  );
}

function DayPanel({ date, day }: { date: string; day: CalendarDay }) {
  const { t, locale, health } = useBoard();
  const empty = !day.phases.length && !day.milestones.length && !day.meetings.length && !day.deliverables.length && !day.inputs.length;
  return (
    <Card>
      <div className="border-b px-3 py-2 text-sm font-semibold capitalize">{dayDate(date, locale)}</div>
      {empty ? (
        <Empty>{t.calendar.emptyDay}</Empty>
      ) : (
        <div className="flex flex-col gap-3 p-3">
          <Group title={t.calendar.meetings} show={day.meetings.length > 0}>
            {day.meetings.map((m) => (
              <Row key={m.id} meta={m.time}>
                <ItemLink collection="meetings" id={m.id}>
                  {m.number ? `#${m.number} ` : ""}
                  {m.title}
                </ItemLink>
                <StatusChip status={m.status} overdue={meetingState(m, health.today) === "unconfirmed"} />
              </Row>
            ))}
          </Group>
          <Group title={t.calendar.phases} show={day.phases.length > 0}>
            {day.phases.map((p) => (
              <Row key={p.id} meta={`${shortDate(p.start, locale)} – ${shortDate(p.end, locale)}`}>
                <ItemLink collection="phases" id={p.id}>
                  {p.name}
                </ItemLink>
                <StatusChip status={p.status} />
              </Row>
            ))}
          </Group>
          <Group title={t.calendar.milestones} show={day.milestones.length > 0}>
            {day.milestones.map((m) => (
              <Row key={m.id}>
                <ItemLink collection="tasks" id={m.id}>
                  ◆ {m.name}
                </ItemLink>
                <StatusChip status={m.status} />
              </Row>
            ))}
          </Group>
          <Group title={t.calendar.deliverables} show={day.deliverables.length > 0}>
            {day.deliverables.map((d) => (
              <Row key={d.id}>
                <ItemLink collection="deliverables" id={d.id}>
                  {d.name}
                </ItemLink>
                <StatusChip status={d.status} overdue={d.status !== "accepted" && d.due! < health.today} />
              </Row>
            ))}
          </Group>
          <Group title={t.calendar.inputs} show={day.inputs.length > 0}>
            {day.inputs.map((i) => (
              <Row key={i.id} meta={i.ref}>
                <ItemLink collection="inputs" id={i.id}>
                  {i.name}
                </ItemLink>
                <StatusChip status={i.status} overdue={i.due! < health.today} />
              </Row>
            ))}
          </Group>
        </div>
      )}
    </Card>
  );
}

function Group({ title, show, children }: { title: string; show: boolean; children: ReactNode }) {
  if (!show) return null;
  return (
    <div className="flex flex-col gap-1.5">
      <div className="text-muted-foreground text-[11px] font-medium tracking-wide uppercase">{title}</div>
      {children}
    </div>
  );
}

function Row({ meta, children }: { meta?: string; children: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[13px]">
      {meta ? <span className="text-muted-foreground tabular w-28 shrink-0 text-xs">{meta}</span> : null}
      {children}
    </div>
  );
}
