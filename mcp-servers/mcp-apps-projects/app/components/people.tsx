import type { Stakeholder } from "@shared/model";
import { Section } from "@kit/components/section";
import { Table, TableBody, TableCell, TableGroupRow, TableHead, TableHeader, TableRow } from "@kit/ui/table";
import { cn } from "@kit/lib/utils";
import { matches, useBoard } from "@/lib/board";
import { Card, Empty, ItemLink } from "./bits";

const HELD = new Set(["held", "documented"]);

export function StakeholdersTab({ query }: { query: string }) {
  const { project, t, index } = useBoard();
  const list = project.stakeholders.filter((s) => matches(query, s.name, s.role, s.org, s.group, s.location, s.note));
  const client = list.filter((s) => !s.ourTeam);
  const groups = [...new Set(list.map((s) => (s.ourTeam ? t.ourTeam : s.group || "—")))];

  const meetingsOf = (s: Stakeholder) => {
    const ms = project.meetings.filter((m) => m.stakeholderIds.includes(s.id));
    return { held: ms.filter((m) => HELD.has(m.status)).length, total: ms.filter((m) => m.status !== "cancelled").length };
  };

  return (
    <div className="flex flex-col gap-6">
      <Section title={t.map}>
        <PowerInterest people={client} />
      </Section>
      <Section title={t.register} meta={list.length}>
        <Card>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t.participants}</TableHead>
                <TableHead>{t.role}</TableHead>
                <TableHead>{t.org}</TableHead>
                <TableHead>{t.location}</TableHead>
                <TableHead>{t.power}</TableHead>
                <TableHead>{t.interest}</TableHead>
                <TableHead>{t.attitude}</TableHead>
                <TableHead>{t.interviews}</TableHead>
                <TableHead>{t.raised}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {groups.map((group) => [
                <TableGroupRow key={`g-${group}`} colSpan={9}>
                  <span className="text-xs font-semibold">{group}</span>
                </TableGroupRow>,
                ...list
                  .filter((s) => (s.ourTeam ? t.ourTeam : s.group || "—") === group)
                  .map((s) => {
                    const m = meetingsOf(s);
                    const ref = { collection: "stakeholders" as const, id: s.id };
                    const raised = index.linked(ref, "problems").length + index.linked(ref, "requirements").length;
                    return (
                      <TableRow key={s.id}>
                        <TableCell className="font-medium">
                          <ItemLink collection="stakeholders" id={s.id} className="decoration-transparent">
                            {s.name}
                          </ItemLink>
                        </TableCell>
                        <TableCell className="text-muted-foreground max-w-[260px] text-xs whitespace-normal">{s.role}</TableCell>
                        <TableCell className="text-muted-foreground text-xs">{s.org}</TableCell>
                        <TableCell className="text-muted-foreground text-xs">{s.location}</TableCell>
                        <TableCell>
                          <Level value={s.influence} />
                        </TableCell>
                        <TableCell>
                          <Level value={s.interest} />
                        </TableCell>
                        <TableCell className="text-muted-foreground text-xs">{t.attitude_[s.attitude]}</TableCell>
                        <TableCell className="tabular text-xs">
                          {m.total ? (
                            <span className={cn(m.held === m.total ? "text-success" : "text-muted-foreground")}>
                              {m.held}/{m.total}
                            </span>
                          ) : (
                            <span className="text-subtle-foreground">—</span>
                          )}
                        </TableCell>
                        <TableCell className="tabular text-muted-foreground text-xs">{raised || "—"}</TableCell>
                      </TableRow>
                    );
                  }),
              ])}
            </TableBody>
          </Table>
          {!list.length && <Empty>{t.none}</Empty>}
        </Card>
      </Section>
    </div>
  );
}

function Level({ value }: { value: "high" | "medium" | "low" }) {
  const { t } = useBoard();
  const n = value === "high" ? 3 : value === "medium" ? 2 : 1;
  return (
    <span className="inline-flex items-center gap-1.5" title={t.level_[value]}>
      <span className="inline-flex gap-0.5">
        {[1, 2, 3].map((i) => (
          <span key={i} className={cn("h-2.5 w-1 rounded-sm", i <= n ? "bg-foreground/70" : "bg-border")} />
        ))}
      </span>
    </span>
  );
}

/** The classic grid: who to manage closely, keep satisfied, keep informed, or monitor. */
function PowerInterest({ people }: { people: Stakeholder[] }) {
  const { t } = useBoard();
  const high = (v: string) => v === "high";
  const quadrants = [
    { key: "satisfy", who: people.filter((s) => high(s.influence) && !high(s.interest)), tint: "var(--warning)" },
    { key: "manage", who: people.filter((s) => high(s.influence) && high(s.interest)), tint: "var(--danger)" },
    { key: "monitor", who: people.filter((s) => !high(s.influence) && !high(s.interest)), tint: "var(--subtle-foreground)" },
    { key: "inform", who: people.filter((s) => !high(s.influence) && high(s.interest)), tint: "var(--info)" },
  ] as const;
  return (
    <div className="flex gap-2">
      <div className="text-muted-foreground flex w-5 items-center justify-center">
        <span className="-rotate-90 text-[11px] whitespace-nowrap">{t.power} ↑</span>
      </div>
      <div className="flex flex-1 flex-col gap-1">
        <div className="grid grid-cols-2 gap-2">
          {quadrants.map((q) => (
            <Card key={q.key} className="flex min-h-[120px] flex-col gap-2 px-3 py-2.5" >
              <div className="flex items-center gap-2 text-xs font-semibold">
                <span className="size-2 rounded-full" style={{ background: q.tint }} />
                {t.quadrants[q.key]}
                <span className="text-muted-foreground tabular font-normal">{q.who.length}</span>
              </div>
              <div className="flex flex-wrap gap-1">
                {q.who.map((s) => (
                  <ItemLink
                    key={s.id}
                    collection="stakeholders"
                    id={s.id}
                    className="bg-muted hover:bg-accent rounded-md border px-1.5 py-0.5 text-xs no-underline"
                  >
                    {s.name}
                    {s.role && <span className="text-subtle-foreground"> · {s.role.split(/[,;]/)[0]}</span>}
                  </ItemLink>
                ))}
              </div>
            </Card>
          ))}
        </div>
        <div className="text-muted-foreground text-right text-[11px]">{t.interest} →</div>
      </div>
    </div>
  );
}
