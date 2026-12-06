import { Section } from "@kit/components/section";
import { Table, TableBody, TableCell, TableGroupRow, TableHead, TableHeader, TableRow } from "@kit/ui/table";
import { cn } from "@kit/lib/utils";
import { FileText, X } from "lucide-react";
import type { ReactNode } from "react";
import { labelOf } from "@shared/trace";
import { COLLECTION_NAMES, type Collection } from "@shared/model";
import { dayDate, matches, shortDate, useBoard, type ItemRef } from "@/lib/board";
import { Areas, Card, Empty, ItemLink, People, PriorityChip, SeverityChip, Sources, StatusChip } from "./bits";

const HELD = new Set(["held", "documented"]);

export function TraceTab({ query }: { query: string }) {
  const { project, t, index, problems, meetings, areas, locale } = useBoard();
  const reqs = project.requirements.filter((r) => matches(query, r.title, r.description));

  const meetingsOf = (ref: ItemRef) =>
    index
      .linked(ref, "meetings")
      .map((id) => meetings.get(id)!)
      .filter(Boolean)
      .toSorted((a, b) => a.date.localeCompare(b.date));

  const answered = new Set(project.requirements.flatMap((r) => r.problemIds));
  const gaps = {
    reqNoSource: project.requirements.filter((r) => !r.sourceIds.length),
    problemNoReq: project.problems.filter((p) => (p.status === "open" || p.status === "confirmed") && !answered.has(p.id)),
    areaNoMeeting: project.areas.filter((a) => !project.meetings.some((m) => m.areaIds.includes(a.id) && m.status !== "cancelled")),
  };
  const gapCount = gaps.reqNoSource.length + gaps.problemNoReq.length + gaps.areaNoMeeting.length;

  const coverage = project.areas.map((a) => {
    const ms = project.meetings.filter((m) => m.areaIds.includes(a.id) && m.status !== "cancelled" && m.status !== "moved");
    return {
      area: a,
      held: ms.filter((m) => HELD.has(m.status)).length,
      planned: ms.filter((m) => !HELD.has(m.status)).length,
      problems: project.problems.filter((p) => p.areaIds.includes(a.id)).length,
      requirements: project.requirements.filter((r) => r.areaIds.includes(a.id)).length,
      raid: project.raid.filter((r) => r.areaIds.includes(a.id) && r.status === "open").length,
    };
  });
  const max = {
    held: Math.max(1, ...coverage.map((c) => c.held)),
    planned: Math.max(1, ...coverage.map((c) => c.planned)),
    problems: Math.max(1, ...coverage.map((c) => c.problems)),
    requirements: Math.max(1, ...coverage.map((c) => c.requirements)),
    raid: Math.max(1, ...coverage.map((c) => c.raid)),
  };
  const groups = [...new Set(project.areas.map((a) => a.group || "—"))];

  return (
    <div className="flex flex-col gap-6">
      <Section title={t.rtm} meta={reqs.length}>
        <p className="text-muted-foreground -mt-1 text-xs">{t.rtmHint}</p>
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t.requirement}</TableHead>
                <TableHead>{t.priority}</TableHead>
                <TableHead>{t.problems}</TableHead>
                <TableHead>{t.askedBy}</TableHead>
                <TableHead>{t.interviews}</TableHead>
                <TableHead>{t.sources}</TableHead>
                <TableHead>{t.areas}</TableHead>
                <TableHead>{t.status}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {reqs.map((r) => {
                const ms = meetingsOf({ collection: "requirements", id: r.id });
                return (
                  <TableRow key={r.id} className="align-top">
                    <TableCell className="max-w-[320px] py-2 whitespace-normal">
                      <ItemLink collection="requirements" id={r.id} className="font-medium decoration-transparent">
                        {r.title}
                      </ItemLink>
                    </TableCell>
                    <TableCell>
                      <PriorityChip priority={r.priority} />
                    </TableCell>
                    <TableCell className="max-w-[260px] py-2 whitespace-normal">
                      {r.problemIds.length ? (
                        <span className="flex flex-col gap-0.5">
                          {r.problemIds.map((id) => (
                            <ItemLink key={id} collection="problems" id={id} className="text-xs decoration-transparent">
                              {problems.get(id)?.title ?? id}
                            </ItemLink>
                          ))}
                        </span>
                      ) : (
                        <span className="text-subtle-foreground">—</span>
                      )}
                    </TableCell>
                    <TableCell className="max-w-[180px] whitespace-normal">
                      <People ids={r.stakeholderIds} />
                    </TableCell>
                    <TableCell className="max-w-[140px] whitespace-normal">
                      <span className="flex flex-wrap gap-1">
                        {ms.map((m) => (
                          <ItemLink key={m.id} collection="meetings" id={m.id} className="tabular text-xs decoration-transparent">
                            {m.number ? `№${m.number}` : shortDate(m.date, locale)}
                          </ItemLink>
                        ))}
                        {!ms.length && <span className="text-subtle-foreground">—</span>}
                      </span>
                    </TableCell>
                    <TableCell className="max-w-[220px] whitespace-normal">
                      <Sources ids={r.sourceIds} />
                    </TableCell>
                    <TableCell className="max-w-[120px] whitespace-normal">
                      <Areas ids={r.areaIds} />
                    </TableCell>
                    <TableCell>
                      <StatusChip status={r.status} />
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
          {!reqs.length && <Empty>{t.none}</Empty>}
        </Card>
      </Section>

      <div className="grid gap-6 xl:grid-cols-[3fr_2fr]">
        <Section title={t.coverage} meta={project.areas.length}>
          <p className="text-muted-foreground -mt-1 text-xs">{t.coverageHint}</p>
          <Card>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t.areas}</TableHead>
                  <TableHead className="text-center">{t.meetingsHeld}</TableHead>
                  <TableHead className="text-center">{t.meetingsPlanned}</TableHead>
                  <TableHead className="text-center">{t.problems}</TableHead>
                  <TableHead className="text-center">{t.tabs.requirements}</TableHead>
                  <TableHead className="text-center">RAID</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {groups.map((group) => [
                  <TableGroupRow key={`g-${group}`} colSpan={6}>
                    <span className="text-xs font-semibold">{group}</span>
                  </TableGroupRow>,
                  ...coverage
                    .filter((c) => (c.area.group || "—") === group)
                    .map((c) => (
                      <TableRow key={c.area.id}>
                        <TableCell className="max-w-[300px] whitespace-normal">
                          <span className="inline-flex items-center gap-2">
                            <Areas ids={[c.area.id]} />
                            <span className="text-xs">{c.area.name}</span>
                          </span>
                        </TableCell>
                        <Heat value={c.held} max={max.held} color="var(--success)" />
                        <Heat value={c.planned} max={max.planned} color="var(--info)" />
                        <Heat value={c.problems} max={max.problems} color="var(--warning)" />
                        <Heat value={c.requirements} max={max.requirements} color="var(--complete)" />
                        <Heat value={c.raid} max={max.raid} color="var(--danger)" />
                      </TableRow>
                    )),
                ])}
              </TableBody>
            </Table>
          </Card>
        </Section>

        <Section title={t.gaps} meta={gapCount}>
          <Card className="divide-y">
            {!gapCount && <p className="text-muted-foreground px-3 py-4 text-sm">{t.noGaps}</p>}
            <GapList title={t.problemNoReq} items={gaps.problemNoReq.map((p) => ({ collection: "problems", id: p.id, label: p.title, extra: <SeverityChip severity={p.severity} /> }))} />
            <GapList title={t.reqNoSource} items={gaps.reqNoSource.map((r) => ({ collection: "requirements", id: r.id, label: r.title }))} />
            <GapList
              title={t.areaNoMeeting}
              items={gaps.areaNoMeeting.map((a) => ({ collection: "areas", id: a.id, label: `${a.code} · ${areas.get(a.id)?.name}` }))}
            />
          </Card>
        </Section>
      </div>
    </div>
  );
}

function Heat({ value, max, color }: { value: number; max: number; color: string }) {
  const strength = value ? 12 + Math.round((value / max) * 48) : 0;
  return (
    <TableCell className="p-1 text-center">
      <span
        className={cn("tabular inline-flex h-7 w-full min-w-10 items-center justify-center rounded text-xs", !value && "text-subtle-foreground")}
        style={{ background: value ? `color-mix(in srgb, ${color} ${strength}%, transparent)` : undefined }}
      >
        {value || "·"}
      </span>
    </TableCell>
  );
}

function GapList({ title, items }: { title: string; items: { collection: Collection; id: string; label: string; extra?: ReactNode }[] }) {
  if (!items.length) return null;
  return (
    <div className="flex flex-col gap-1 px-3 py-2.5">
      <div className="text-warning text-xs font-semibold">
        {title} · {items.length}
      </div>
      {items.map((item) => (
        <div key={item.id} className="flex items-center gap-2 text-[13px]">
          <ItemLink collection={item.collection} id={item.id} className="min-w-0 flex-1 truncate decoration-transparent">
            {item.label}
          </ItemLink>
          {item.extra}
        </div>
      ))}
    </div>
  );
}

/** The side panel: one item, its fields, and everything linked to it, each a step further. */
export function TracePanel({ selected, onClose, history, onBack }: { selected: ItemRef; onClose: () => void; history: number; onBack: () => void }) {
  const board = useBoard();
  const { project, t, index, locale } = board;
  const item = (project[selected.collection] as Record<string, unknown>[]).find((x) => x.id === selected.id);
  if (!item) return null;
  const neighbours = index.neighbours(selected);
  const order = COLLECTION_NAMES.filter((c) => neighbours.has(c));
  const str = (key: string) => (typeof item[key] === "string" && item[key] ? (item[key] as string) : null);
  const status = str("status");
  const severity = str("severity");
  const priority = str("priority");
  const date = str("date") ?? str("due") ?? str("start");

  return (
    <aside className="bg-card fixed top-0 right-0 bottom-0 z-40 flex w-full max-w-[440px] flex-col border-l shadow-xl">
      <div className="flex items-start gap-2 border-b px-4 py-3">
        <div className="min-w-0 flex-1">
          <div className="text-muted-foreground text-[11px] tracking-wide uppercase">
            {t.traceTitle} · {t.collections[selected.collection]}
          </div>
          <h2 className="text-[15px] leading-snug font-semibold">{labelOf(item)}</h2>
          <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
            {status && <StatusChip status={status} />}
            {severity && <SeverityChip severity={severity} />}
            {priority && <PriorityChip priority={priority} />}
            {date && <span className="text-muted-foreground tabular text-xs">{dayDate(date, locale)}</span>}
            {str("time") && <span className="text-muted-foreground text-xs">{str("time")}</span>}
          </div>
        </div>
        <div className="flex shrink-0 gap-1">
          {history > 0 && (
            <button type="button" onClick={onBack} className="text-muted-foreground hover:text-foreground rounded px-1.5 text-xs">
              ←
            </button>
          )}
          <button type="button" onClick={onClose} aria-label={t.close} className="text-muted-foreground hover:text-foreground rounded p-1">
            <X className="size-4" />
          </button>
        </div>
      </div>
      <div key={`${selected.collection}:${selected.id}`} className="flex-1 overflow-y-auto px-4 py-3">
        <Details item={item} collection={selected.collection} />
        {order.length === 0 && <p className="text-muted-foreground text-sm">{t.traceEmpty}</p>}
        <div className="mt-3 flex flex-col gap-4">
          {order.map((collection) => {
            const ids = neighbours.get(collection)!;
            return (
              <section key={collection} className="flex flex-col gap-1">
                <h3 className="text-muted-foreground text-[11px] font-semibold tracking-wide uppercase">
                  {t.collections[collection]} · {ids.length}
                </h3>
                {ids.map((id) => {
                  const other = (project[collection] as Record<string, unknown>[]).find((x) => x.id === id)!;
                  const otherDate = (other.date ?? other.due) as string | undefined;
                  return (
                    <ItemLink key={id} collection={collection} id={id} className="hover:bg-muted flex items-center gap-2 rounded px-1.5 py-1 text-[13px] no-underline">
                      {collection === "sources" && <FileText className="text-muted-foreground size-3.5 shrink-0" />}
                      {collection === "areas" && <span className="bg-muted rounded border px-1 font-mono text-[10.5px]">{String(other.code)}</span>}
                      <span className="min-w-0 flex-1 truncate">{labelOf(other)}</span>
                      {otherDate && <span className="text-subtle-foreground tabular shrink-0 text-[11px]">{shortDate(otherDate, locale)}</span>}
                    </ItemLink>
                  );
                })}
              </section>
            );
          })}
        </div>
      </div>
    </aside>
  );
}

function Details({ item, collection }: { item: Record<string, unknown>; collection: Collection }) {
  const { t, sources, canOpen, openSource } = useBoard();
  const rows: [string, ReactNode][] = [];
  const add = (label: string, value: unknown) => {
    if (typeof value === "string" && value.trim()) rows.push([label, <span className="whitespace-pre-wrap">{value}</span>]);
  };
  add(t.role, item.role);
  add(t.org, item.org);
  add(t.location, item.location);
  add(t.topic, item.agenda);
  add("", item.description);
  add(t.note, item.note);
  add(t.resolution, item.resolution);
  if (collection === "stakeholders") {
    rows.push([t.power, t.level_[item.influence as string]]);
    rows.push([t.interest, t.level_[item.interest as string]]);
    rows.push([t.attitude, t.attitude_[item.attitude as string]]);
  }
  if (collection === "sources") {
    const source = sources.get(item.id as string)!;
    rows.push([t.records, t.sourceKind_[source.kind]]);
    if (source.path) rows.push(["", <code className="text-[11px] break-all">{source.path}</code>]);
    if (canOpen(source)) {
      rows.push([
        "",
        <button type="button" className="text-info text-xs underline" onClick={() => openSource(source)}>
          {t.open} ↗
        </button>,
      ]);
    }
  }
  if (!rows.length) return null;
  return (
    <dl className="flex flex-col gap-2 text-[13px]">
      {rows.map(([label, value], i) => (
        <div key={i} className="flex flex-col gap-0.5">
          {label && <dt className="text-muted-foreground text-[11px]">{label}</dt>}
          <dd className="leading-snug">{value}</dd>
        </div>
      ))}
    </dl>
  );
}
