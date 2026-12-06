import { RAID_TYPES, SEVERITIES } from "@shared/model";
import { Section } from "@kit/components/section";
import { Table, TableBody, TableCell, TableGroupRow, TableHead, TableHeader, TableRow } from "@kit/ui/table";
import { cn } from "@kit/lib/utils";
import { useState } from "react";
import { matches, shortDate, useBoard } from "@/lib/board";
import { Areas, Card, Empty, ItemLink, People, PriorityChip, SeverityChip, Sources, StatusChip } from "./bits";

const rank = (s: string) => SEVERITIES.indexOf(s as (typeof SEVERITIES)[number]);

export function ProblemsTab({ query }: { query: string }) {
  const { project, t, index, requirements } = useBoard();
  const list = project.problems
    .filter((p) => matches(query, p.title, p.description))
    .toSorted((a, b) => rank(a.severity) - rank(b.severity));
  return (
    <Card>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t.problem}</TableHead>
            <TableHead>{t.severity}</TableHead>
            <TableHead>{t.areas}</TableHead>
            <TableHead>{t.raisedBy}</TableHead>
            <TableHead>{t.sources}</TableHead>
            <TableHead>{t.answeredBy}</TableHead>
            <TableHead>{t.status}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {list.map((p) => {
            const answers = index.linked({ collection: "problems", id: p.id }, "requirements");
            return (
              <TableRow key={p.id} className="align-top">
                <TableCell className="max-w-[420px] py-2 whitespace-normal">
                  <ItemLink collection="problems" id={p.id} className="font-medium decoration-transparent">
                    {p.title}
                  </ItemLink>
                  {p.description && <div className="text-muted-foreground line-clamp-2 text-xs">{p.description}</div>}
                </TableCell>
                <TableCell>
                  <SeverityChip severity={p.severity} />
                </TableCell>
                <TableCell className="max-w-[140px] whitespace-normal">
                  <Areas ids={p.areaIds} />
                </TableCell>
                <TableCell className="max-w-[200px] whitespace-normal">
                  <People ids={p.stakeholderIds} />
                </TableCell>
                <TableCell className="max-w-[220px] whitespace-normal">
                  <Sources ids={p.sourceIds} />
                </TableCell>
                <TableCell className="max-w-[240px] whitespace-normal">
                  {answers.length ? (
                    <span className="flex flex-col gap-0.5">
                      {answers.map((id) => (
                        <ItemLink key={id} collection="requirements" id={id} className="text-xs decoration-transparent">
                          {requirements.get(id)?.title ?? id}
                        </ItemLink>
                      ))}
                    </span>
                  ) : (
                    <span className="text-warning text-xs">—</span>
                  )}
                </TableCell>
                <TableCell>
                  <StatusChip status={p.status} />
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
      {!list.length && <Empty>{t.none}</Empty>}
    </Card>
  );
}

export function RequirementsTab({ query }: { query: string }) {
  const { project, t, areas } = useBoard();
  const list = project.requirements.filter((r) => matches(query, r.title, r.description));
  const groups = [...new Set(list.map((r) => areas.get(r.areaIds[0] ?? "")?.group || "—"))];
  return (
    <Card>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t.requirement}</TableHead>
            <TableHead>{t.priority}</TableHead>
            <TableHead>{t.areas}</TableHead>
            <TableHead>{t.askedBy}</TableHead>
            <TableHead>{t.problems}</TableHead>
            <TableHead>{t.sources}</TableHead>
            <TableHead>{t.status}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {groups.map((group) => [
            <TableGroupRow key={`g-${group}`} colSpan={7}>
              <span className="text-xs font-semibold">{group}</span>
              <span className="text-muted-foreground tabular text-xs">
                {list.filter((r) => (areas.get(r.areaIds[0] ?? "")?.group || "—") === group).length}
              </span>
            </TableGroupRow>,
            ...list
              .filter((r) => (areas.get(r.areaIds[0] ?? "")?.group || "—") === group)
              .map((r) => (
                <TableRow key={r.id} className="align-top">
                  <TableCell className="max-w-[420px] py-2 whitespace-normal">
                    <ItemLink collection="requirements" id={r.id} className="font-medium decoration-transparent">
                      {r.title}
                    </ItemLink>
                    {r.description && <div className="text-muted-foreground line-clamp-2 text-xs">{r.description}</div>}
                  </TableCell>
                  <TableCell>
                    <PriorityChip priority={r.priority} />
                  </TableCell>
                  <TableCell className="max-w-[140px] whitespace-normal">
                    <Areas ids={r.areaIds} />
                  </TableCell>
                  <TableCell className="max-w-[200px] whitespace-normal">
                    <People ids={r.stakeholderIds} />
                  </TableCell>
                  <TableCell className="tabular text-muted-foreground text-xs">{r.problemIds.length || "—"}</TableCell>
                  <TableCell className="max-w-[220px] whitespace-normal">
                    <Sources ids={r.sourceIds} />
                  </TableCell>
                  <TableCell>
                    <StatusChip status={r.status} />
                  </TableCell>
                </TableRow>
              )),
          ])}
        </TableBody>
      </Table>
      {!list.length && <Empty>{t.none}</Empty>}
    </Card>
  );
}

export function RaidTab({ query }: { query: string }) {
  const { project, t, health, locale } = useBoard();
  const [showClosed, setShowClosed] = useState(false);
  const list = project.raid.filter((r) => (showClosed || r.status === "open") && matches(query, r.title, r.description, r.resolution));
  const types = RAID_TYPES.filter((type) => list.some((r) => r.type === type));
  return (
    <div className="flex flex-col gap-5">
      <label className="text-muted-foreground flex items-center gap-2 self-end text-xs">
        <input type="checkbox" checked={showClosed} onChange={(e) => setShowClosed(e.target.checked)} />
        {t.showClosed}
      </label>
      {types.map((type) => (
        <Section key={type} title={t.raidTypes[type]} meta={list.filter((r) => r.type === type).length}>
          <Card>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t.topic}</TableHead>
                  <TableHead>{t.severity}</TableHead>
                  <TableHead>{t.participants}</TableHead>
                  <TableHead>{t.owner}</TableHead>
                  <TableHead>{t.due}</TableHead>
                  <TableHead>{t.sources}</TableHead>
                  <TableHead>{t.status}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {list
                  .filter((r) => r.type === type)
                  .toSorted((a, b) => (a.due ?? "9").localeCompare(b.due ?? "9") || rank(a.severity) - rank(b.severity))
                  .map((r) => {
                    const late = r.status === "open" && r.due !== undefined && r.due < health.today;
                    return (
                      <TableRow key={r.id} className="align-top">
                        <TableCell className="max-w-[460px] py-2 whitespace-normal">
                          <ItemLink collection="raid" id={r.id} className="font-medium decoration-transparent">
                            {r.title}
                          </ItemLink>
                          {r.description && <div className="text-muted-foreground line-clamp-3 text-xs">{r.description}</div>}
                          {r.resolution && (
                            <div className="text-success mt-0.5 text-xs">
                              {t.resolution}: {r.resolution}
                            </div>
                          )}
                        </TableCell>
                        <TableCell>
                          <SeverityChip severity={r.severity} />
                        </TableCell>
                        <TableCell className="max-w-[200px] whitespace-normal">
                          <People ids={r.stakeholderIds} />
                        </TableCell>
                        <TableCell className="max-w-[160px] whitespace-normal">
                          <People ids={r.ownerIds} />
                        </TableCell>
                        <TableCell className={cn("tabular text-xs", late ? "text-danger" : "text-muted-foreground")}>
                          {r.due ? shortDate(r.due, locale) : "—"}
                        </TableCell>
                        <TableCell className="max-w-[220px] whitespace-normal">
                          <Sources ids={r.sourceIds} />
                        </TableCell>
                        <TableCell>
                          <StatusChip status={r.status} overdue={late} />
                        </TableCell>
                      </TableRow>
                    );
                  })}
              </TableBody>
            </Table>
          </Card>
        </Section>
      ))}
      {!types.length && <Empty>{t.none}</Empty>}
    </div>
  );
}
