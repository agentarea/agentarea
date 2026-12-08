import { addDays, daysBetween } from "@shared/health";
import { Section } from "@kit/components/section";
import { Stat, StatGroup } from "@kit/components/stat";
import { AlertTriangle, CalendarClock, CalendarDays, Flag, Inbox, MessagesSquare, ListChecks, Users } from "lucide-react";
import type { ReactNode } from "react";
import { dayDate, shortDate, useBoard, type Collection } from "@/lib/board";
import { Card, ItemLink, People, RagDot } from "./bits";
import { Gantt, meetingState } from "./gantt";

export function Overview() {
  const { project, health, t, locale } = useBoard();
  const m = health.metrics;
  return (
    <div className="flex flex-col gap-5">
      <StatGroup label="KPI" className="lg:grid-cols-6">
        <Stat
          icon={<MessagesSquare />}
          label={t.kpi.meetings}
          value={`${m.meetings.held} / ${m.meetings.total}`}
          note={`${m.meetings.documented} ${t.kpi.documented}`}
        />
        <Stat
          icon={<Inbox />}
          label={t.kpi.inputs}
          value={`${m.inputs.received} / ${m.inputs.total}`}
          note={`${m.inputs.partial} ${t.kpi.partial}`}
          tone={m.inputs.overdue > m.inputs.total * 0.3 ? "danger" : undefined}
        />
        <Stat
          icon={<AlertTriangle />}
          label={t.kpi.problems}
          value={m.problems.open}
          note={`${m.problems.critical} ${t.kpi.critical}`}
        />
        <Stat icon={<ListChecks />} label={t.kpi.requirements} value={m.requirements.total} note={`${m.requirements.agreed} ${t.kpi.agreed}`} />
        <Stat
          icon={<Users />}
          label={t.kpi.stakeholders}
          value={`${m.stakeholders.interviewed} / ${m.stakeholders.total}`}
          note={`${m.stakeholders.planned} ${t.kpi.planned}`}
        />
        <Stat
          icon={<Flag />}
          label={t.kpi.milestone}
          value={m.nextMilestone ? shortDate(m.nextMilestone.date, locale) : t.kpi.noMilestone}
          note={m.nextMilestone ? `${m.nextMilestone.name} · ${t.inDays(m.nextMilestone.inDays)}` : undefined}
        />
      </StatGroup>

      <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
        {health.streams.map((s) => (
          <Card key={s.key} className="flex items-start gap-3 px-3 py-2.5">
            <RagDot rag={s.rag} className="mt-1" />
            <div className="min-w-0">
              <div className="text-[13px] font-medium">{t.streams[s.key]}</div>
              <div className="text-muted-foreground text-xs">{t.streamWhy[s.key](s.counts)}</div>
            </div>
          </Card>
        ))}
      </div>

      <Section title={t.gantt.title} meta={`${t.today}: ${dayDate(health.today, locale)}`}>
        <Gantt
          phases={project.phases}
          tasks={project.tasks}
          meetings={project.meetings}
          deliverables={project.deliverables}
          inputs={project.inputs}
          compact
        />
      </Section>

      <div className="grid gap-5 lg:grid-cols-2">
        <Attention />
        <Upcoming />
      </div>
    </div>
  );
}

type Line = { key: string; collection: Collection; id: string; title: string; when: string; detail: ReactNode; late?: number };

function Attention() {
  const { project, health, t, locale } = useBoard();
  const today = health.today;
  const lines: Line[] = [];
  for (const m of project.meetings) {
    if (meetingState(m, today) === "unconfirmed") {
      lines.push({ key: m.id, collection: "meetings", id: m.id, title: m.title, when: m.date, detail: t.gantt.unconfirmed, late: daysBetween(m.date, today) });
    }
  }
  for (const d of project.deliverables) {
    if (d.status !== "accepted" && d.due && d.due < today) {
      lines.push({ key: d.id, collection: "deliverables", id: d.id, title: d.name, when: d.due, detail: t.status_[d.status], late: daysBetween(d.due, today) });
    }
  }
  for (const r of project.raid) {
    if (r.status === "open" && r.due && r.due < today) {
      lines.push({ key: r.id, collection: "raid", id: r.id, title: r.title, when: r.due, detail: t.raidTypes[r.type], late: daysBetween(r.due, today) });
    }
  }
  const overdueInputs = project.inputs.filter((i) => i.status !== "received" && i.status !== "not_needed" && i.due && i.due < today);
  const byOwner = new Map<string, number>();
  for (const i of overdueInputs) for (const f of i.fromIds.length ? i.fromIds : ["—"]) byOwner.set(f, (byOwner.get(f) ?? 0) + 1);
  lines.sort((a, b) => (b.late ?? 0) - (a.late ?? 0));

  return (
    <Section title={t.attention} meta={lines.length + overdueInputs.length || undefined}>
      <Card className="divide-y">
        {overdueInputs.length > 0 && (
          <div className="flex flex-col gap-1.5 px-3 py-2.5">
            <div className="flex items-center gap-2 text-[13px]">
              <Inbox className="text-danger size-3.5" />
              <span className="font-medium">
                {t.inputs}: {overdueInputs.length}
              </span>
            </div>
            <div className="text-muted-foreground flex flex-wrap gap-x-3 gap-y-1 text-xs">
              {[...byOwner]
                .sort((a, b) => b[1] - a[1])
                .map(([owner, n]) => (
                  <span key={owner} className="inline-flex items-center gap-1">
                    {owner === "—" ? "—" : <People ids={[owner]} />}
                    <span className="tabular text-danger">{n}</span>
                  </span>
                ))}
            </div>
          </div>
        )}
        {lines.slice(0, 12).map((line) => (
          <div key={line.key} className="flex items-center gap-3 px-3 py-2 text-[13px]">
            <span className="text-danger tabular w-16 shrink-0 text-xs">{line.late ? t.daysAgo(line.late) : shortDate(line.when, locale)}</span>
            <ItemLink collection={line.collection} id={line.id} className="min-w-0 flex-1 truncate">
              {line.title}
            </ItemLink>
            <span className="text-muted-foreground shrink-0 text-xs">{line.detail}</span>
          </div>
        ))}
        {!lines.length && !overdueInputs.length && <p className="text-muted-foreground px-3 py-4 text-sm">{t.nothingNeedsAttention}</p>}
      </Card>
    </Section>
  );
}

function Upcoming() {
  const { project, health, t, locale } = useBoard();
  const today = health.today;
  const horizon = addDays(today, 14);
  const events: { date: string; key: string; node: ReactNode; icon: ReactNode }[] = [];
  for (const m of project.meetings) {
    if (m.date >= today && m.date <= horizon && m.status !== "cancelled" && m.status !== "moved") {
      events.push({
        date: m.date,
        key: m.id,
        icon: <CalendarClock className="text-muted-foreground size-3.5" />,
        node: (
          <>
            <ItemLink collection="meetings" id={m.id} className="min-w-0 truncate">
              {m.title}
            </ItemLink>
            <span className="text-subtle-foreground shrink-0 text-xs">{m.time}</span>
          </>
        ),
      });
    }
  }
  for (const x of project.tasks) {
    if (x.milestone && x.start >= today && x.start <= horizon) {
      events.push({
        date: x.start,
        key: x.id,
        icon: <Flag className="text-complete size-3.5" />,
        node: (
          <ItemLink collection="tasks" id={x.id} className="min-w-0 truncate font-medium">
            {x.name}
          </ItemLink>
        ),
      });
    }
  }
  for (const d of project.deliverables) {
    if (d.due && d.due >= today && d.due <= horizon && d.status !== "accepted") {
      events.push({
        date: d.due,
        key: d.id,
        icon: <span className="bg-complete ml-0.5 size-2.5 rotate-45 rounded-[1px]" />,
        node: (
          <ItemLink collection="deliverables" id={d.id} className="min-w-0 truncate">
            {d.name}
          </ItemLink>
        ),
      });
    }
  }
  for (const r of project.raid) {
    if (r.status === "open" && r.due && r.due >= today && r.due <= horizon) {
      events.push({
        date: r.due,
        key: r.id,
        icon: <AlertTriangle className="text-warning size-3.5" />,
        node: (
          <ItemLink collection="raid" id={r.id} className="min-w-0 truncate">
            {r.title}
          </ItemLink>
        ),
      });
    }
  }
  events.sort((a, b) => a.date.localeCompare(b.date));
  const days = [...new Set(events.map((e) => e.date))];

  return (
    <Section title={t.upcoming} meta={events.length || undefined}>
      <Card className="max-h-[420px] divide-y overflow-y-auto">
        {days.map((date) => (
          <div key={date} className="flex gap-3 px-3 py-2">
            <div className="text-muted-foreground flex w-20 shrink-0 items-start gap-1.5 pt-0.5 text-xs">
              <CalendarDays className="size-3.5 shrink-0" />
              <span className="tabular">{dayDate(date, locale)}</span>
            </div>
            <div className="flex min-w-0 flex-1 flex-col gap-1">
              {events
                .filter((e) => e.date === date)
                .map((e) => (
                  <div key={e.key} className="flex min-w-0 items-center gap-2 text-[13px]">
                    {e.icon}
                    {e.node}
                  </div>
                ))}
            </div>
          </div>
        ))}
        {!events.length && <p className="text-muted-foreground px-3 py-4 text-sm">{t.nothingUpcoming}</p>}
      </Card>
    </Section>
  );
}
