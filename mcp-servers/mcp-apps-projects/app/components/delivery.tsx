import { Section } from "@kit/components/section";
import { Table, TableBody, TableCell, TableGroupRow, TableHead, TableHeader, TableRow } from "@kit/ui/table";
import { cn } from "@kit/lib/utils";
import { useMemo } from "react";
import { dayDate, matches, shortDate, useBoard } from "@/lib/board";
import { Areas, Bar, Card, Empty, ItemLink, LinkCount, People, Sources, StackBar, StatusChip } from "./bits";
import { Gantt, meetingState } from "./gantt";

export function PlanTab() {
  const { project, health, t, locale } = useBoard();
  return (
    <div className="flex flex-col gap-5">
      <Gantt phases={project.phases} tasks={project.tasks} lanes={false} />
      <Section title={t.tabs.plan} meta={`${health.metrics.tasks.done} / ${health.metrics.tasks.total}`}>
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t.task}</TableHead>
                <TableHead>{t.start}</TableHead>
                <TableHead>{t.end}</TableHead>
                <TableHead>{t.owner}</TableHead>
                <TableHead>{t.status}</TableHead>
                <TableHead className="w-32">{t.progress}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {[...project.phases.map((p) => p.id), undefined].map((phaseId) => {
                const phase = project.phases.find((p) => p.id === phaseId);
                const tasks = project.tasks.filter((x) => (phaseId ? x.phaseId === phaseId : !x.phaseId));
                if (!phase && !tasks.length) return null;
                return [
                  phase && (
                    <TableGroupRow key={`g-${phase.id}`} colSpan={6}>
                      <ItemLink collection="phases" id={phase.id} className="font-semibold decoration-transparent">
                        {phase.name}
                      </ItemLink>
                      <span className="text-muted-foreground tabular text-xs">
                        {shortDate(phase.start, locale)} – {shortDate(phase.end, locale)}
                      </span>
                      <StatusChip status={phase.status} />
                    </TableGroupRow>
                  ),
                  ...tasks.map((x) => {
                    const late = x.status !== "done" && x.end < health.today;
                    const pct = x.progress ?? (x.status === "done" ? 100 : 0);
                    return (
                      <TableRow key={x.id}>
                        <TableCell className="max-w-[420px] whitespace-normal">
                          <ItemLink collection="tasks" id={x.id} className={cn("decoration-transparent", x.milestone && "font-medium")}>
                            {x.milestone ? "◆ " : ""}
                            {x.name}
                          </ItemLink>
                        </TableCell>
                        <TableCell className="tabular text-muted-foreground">{shortDate(x.start, locale)}</TableCell>
                        <TableCell className={cn("tabular", late ? "text-danger" : "text-muted-foreground")}>{shortDate(x.end, locale)}</TableCell>
                        <TableCell>
                          <People ids={x.ownerIds} />
                        </TableCell>
                        <TableCell>
                          <StatusChip status={x.status} overdue={late} />
                        </TableCell>
                        <TableCell>
                          <Bar value={pct} total={100} />
                        </TableCell>
                      </TableRow>
                    );
                  }),
                ];
              })}
            </TableBody>
          </Table>
        </Card>
      </Section>
    </div>
  );
}

export function MeetingsTab({ query }: { query: string }) {
  const { project, health, t, locale, index, people } = useBoard();
  const today = health.today;
  const list = project.meetings
    .filter((m) =>
      matches(query, m.title, m.agenda, m.note, ...m.stakeholderIds.map((id) => people.get(id)?.name)),
    )
    .toSorted((a, b) => a.date.localeCompare(b.date) || (a.number ?? 0) - (b.number ?? 0));
  const days = [...new Set(list.map((m) => m.date))];
  const counts = { documented: 0, held: 0, unconfirmed: 0, planned: 0, off: 0 };
  for (const m of project.meetings) counts[meetingState(m, today)] += 1;

  return (
    <div className="flex flex-col gap-4">
      <Card className="flex flex-col gap-2 px-3 py-2.5">
        <StackBar
          parts={[
            { value: counts.documented, color: "var(--success)", label: t.status_.documented },
            { value: counts.held, color: "var(--info)", label: t.gantt.noProtocol },
            { value: counts.unconfirmed, color: "var(--warning)", label: t.gantt.unconfirmed },
            { value: counts.planned, color: "var(--border)", label: t.gantt.planned },
          ]}
        />
        <div className="text-muted-foreground tabular flex flex-wrap gap-x-4 gap-y-1 text-xs">
          <span>
            {t.status_.documented}: {counts.documented}
          </span>
          <span>
            {t.gantt.noProtocol}: {counts.held}
          </span>
          <span className={counts.unconfirmed ? "text-warning" : undefined}>
            {t.gantt.unconfirmed}: {counts.unconfirmed}
          </span>
          <span>
            {t.gantt.planned}: {counts.planned}
          </span>
        </div>
      </Card>
      <Card>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-10">{t.number}</TableHead>
              <TableHead>{t.time}</TableHead>
              <TableHead>{t.participants}</TableHead>
              <TableHead>{t.topic}</TableHead>
              <TableHead>{t.areas}</TableHead>
              <TableHead>{t.status}</TableHead>
              <TableHead>{t.records}</TableHead>
              <TableHead>{t.findings}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {days.map((date) => [
              <TableGroupRow key={`d-${date}`} colSpan={8}>
                <span className={cn("text-xs font-semibold capitalize", date === today && "text-danger")}>{dayDate(date, locale)}</span>
                <span className="text-muted-foreground tabular text-xs">{list.filter((m) => m.date === date).length}</span>
              </TableGroupRow>,
              ...list
                .filter((m) => m.date === date)
                .map((m) => {
                  const state = meetingState(m, today);
                  const found =
                    index.linked({ collection: "meetings", id: m.id }, "problems").length +
                    index.linked({ collection: "meetings", id: m.id }, "requirements").length +
                    index.linked({ collection: "meetings", id: m.id }, "raid").length;
                  return (
                    <TableRow key={m.id} className={cn(state === "off" && "opacity-50")}>
                      <TableCell className="text-muted-foreground tabular">{m.number ?? ""}</TableCell>
                      <TableCell className="text-muted-foreground tabular text-xs">{m.time}</TableCell>
                      <TableCell className="max-w-[220px] whitespace-normal">
                        <People ids={m.stakeholderIds} max={4} />
                      </TableCell>
                      <TableCell className="max-w-[420px] whitespace-normal">
                        <ItemLink collection="meetings" id={m.id} className="decoration-transparent">
                          <span className="line-clamp-2">{m.title}</span>
                        </ItemLink>
                        {m.note && <div className="text-subtle-foreground line-clamp-1 text-[11px]">{m.note}</div>}
                      </TableCell>
                      <TableCell className="max-w-[160px] whitespace-normal">
                        <Areas ids={m.areaIds} />
                      </TableCell>
                      <TableCell>
                        <StatusChip status={state === "unconfirmed" ? "unconfirmed" : m.status} />
                      </TableCell>
                      <TableCell className="max-w-[200px] whitespace-normal">
                        {m.sourceIds.length ? <Sources ids={m.sourceIds} /> : <span className="text-subtle-foreground">—</span>}
                      </TableCell>
                      <TableCell>
                        <LinkCount collection="meetings" id={m.id} count={found} />
                      </TableCell>
                    </TableRow>
                  );
                }),
            ])}
          </TableBody>
        </Table>
        {!list.length && <Empty>{t.none}</Empty>}
      </Card>
    </div>
  );
}

const INPUT_COLOR: Record<string, string> = {
  received: "var(--success)",
  partial: "var(--warning)",
  promised: "var(--info)",
  requested: "var(--border)",
};

export function ArtifactsTab({ query }: { query: string }) {
  const { project, health, t, locale, people, meetings } = useBoard();
  const today = health.today;
  const deliverables = project.deliverables.filter((d) => matches(query, d.name, d.description));
  const inputs = project.inputs.filter((i) =>
    matches(query, i.name, i.note, i.ref, ...i.fromIds.map((id) => people.get(id)?.name)),
  );

  const providers = useMemo(() => {
    const map = new Map<string, { received: number; partial: number; open: number; overdue: number }>();
    for (const i of project.inputs) {
      if (i.status === "not_needed") continue;
      for (const from of i.fromIds.length ? i.fromIds : [""]) {
        const row = map.get(from) ?? { received: 0, partial: 0, open: 0, overdue: 0 };
        if (i.status === "received") row.received += 1;
        else if (i.status === "partial") row.partial += 1;
        else row.open += 1;
        if (i.status !== "received" && i.due && i.due < today) row.overdue += 1;
        map.set(from, row);
      }
    }
    return [...map].sort((a, b) => b[1].open + b[1].partial - (a[1].open + a[1].partial));
  }, [project.inputs, today]);

  return (
    <div className="flex flex-col gap-6">
      <Section title={t.deliverables} meta={`${health.metrics.deliverables.accepted} / ${health.metrics.deliverables.total}`}>
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t.deliverables}</TableHead>
                <TableHead>{t.phase}</TableHead>
                <TableHead>{t.due}</TableHead>
                <TableHead>{t.owner}</TableHead>
                <TableHead>{t.status}</TableHead>
                <TableHead>{t.sources}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {deliverables.map((d) => {
                const late = d.status !== "accepted" && d.due !== undefined && d.due < today;
                return (
                  <TableRow key={d.id}>
                    <TableCell className="max-w-[420px] whitespace-normal">
                      <ItemLink collection="deliverables" id={d.id} className="font-medium decoration-transparent">
                        {d.name}
                      </ItemLink>
                      {d.description && <div className="text-muted-foreground line-clamp-2 text-xs">{d.description}</div>}
                    </TableCell>
                    <TableCell className="text-muted-foreground text-xs">{project.phases.find((p) => p.id === d.phaseId)?.name ?? "—"}</TableCell>
                    <TableCell className={cn("tabular", late ? "text-danger" : "text-muted-foreground")}>{d.due ? shortDate(d.due, locale) : "—"}</TableCell>
                    <TableCell>
                      <People ids={d.ownerIds} />
                    </TableCell>
                    <TableCell>
                      <StatusChip status={d.status} overdue={late} />
                    </TableCell>
                    <TableCell className="max-w-[240px] whitespace-normal">
                      <Sources ids={d.sourceIds} />
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
          {!deliverables.length && <Empty>{t.none}</Empty>}
        </Card>
      </Section>

      <Section
        title={t.inputs}
        meta={`${health.metrics.inputs.received} / ${health.metrics.inputs.total} · ${t.status_.partial.toLowerCase()} ${health.metrics.inputs.partial}`}
      >
        <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-4">
          {providers.map(([from, row]) => {
            const total = row.received + row.partial + row.open;
            return (
              <Card key={from || "none"} className="flex flex-col gap-1.5 px-3 py-2">
                <div className="flex items-center justify-between gap-2 text-[13px]">
                  <span className="truncate font-medium">{from ? <People ids={[from]} /> : "—"}</span>
                  <span className="text-muted-foreground tabular text-xs">
                    {row.received}/{total}
                  </span>
                </div>
                <StackBar
                  parts={[
                    { value: row.received, color: "var(--success)", label: t.status_.received },
                    { value: row.partial, color: "var(--warning)", label: t.status_.partial },
                    { value: row.open, color: row.overdue ? "color-mix(in srgb, var(--danger) 55%, transparent)" : "var(--border)", label: t.status_.requested },
                  ]}
                />
                {row.overdue > 0 && <span className="text-danger tabular text-[11px]">{t.overdue}: {row.overdue}</span>}
              </Card>
            );
          })}
        </div>
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-10">{t.number}</TableHead>
                <TableHead>{t.inputs}</TableHead>
                <TableHead>{t.from}</TableHead>
                <TableHead>{t.requestedAt}</TableHead>
                <TableHead>{t.due}</TableHead>
                <TableHead>{t.status}</TableHead>
                <TableHead>{t.note}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {inputs.map((i) => {
                const late = i.status !== "received" && i.status !== "not_needed" && i.due !== undefined && i.due < today;
                const meeting = i.meetingId ? meetings.get(i.meetingId) : undefined;
                return (
                  <TableRow key={i.id}>
                    <TableCell className="text-muted-foreground tabular text-xs">{i.ref}</TableCell>
                    <TableCell className="max-w-[380px] whitespace-normal">
                      <span className="inline-flex items-start gap-2">
                        <span className="mt-1.5 size-1.5 shrink-0 rounded-full" style={{ background: INPUT_COLOR[i.status] ?? "var(--border)" }} />
                        <ItemLink collection="inputs" id={i.id} className="decoration-transparent">
                          {i.name}
                        </ItemLink>
                      </span>
                    </TableCell>
                    <TableCell>
                      <People ids={i.fromIds} />
                    </TableCell>
                    <TableCell className="text-muted-foreground text-xs">
                      {meeting ? (
                        <ItemLink collection="meetings" id={meeting.id} className="decoration-transparent">
                          {shortDate(meeting.date, locale)}
                          {meeting.number ? ` · №${meeting.number}` : ""}
                        </ItemLink>
                      ) : (
                        "—"
                      )}
                    </TableCell>
                    <TableCell className={cn("tabular text-xs", late ? "text-danger" : "text-muted-foreground")}>
                      {i.due ? shortDate(i.due, locale) : "—"}
                    </TableCell>
                    <TableCell>
                      <StatusChip status={i.status} overdue={late} />
                    </TableCell>
                    <TableCell className="text-muted-foreground max-w-[320px] text-xs whitespace-normal">
                      <span className="line-clamp-2">{i.note}</span>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
          {!inputs.length && <Empty>{t.none}</Empty>}
        </Card>
      </Section>
    </div>
  );
}
