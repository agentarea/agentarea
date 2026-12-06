import type { Rag } from "@shared/model";
import { Chip, type Tone } from "@kit/components/chip";
import { cn } from "@kit/lib/utils";
import { FileText, Link2 } from "lucide-react";
import type { ReactNode } from "react";
import { RAG_TONE, RAG_VAR, useBoard, type Collection } from "@/lib/board";

export function RagDot({ rag, className }: { rag: Rag; className?: string }) {
  return (
    <span
      className={cn("inline-block size-2.5 shrink-0 rounded-full ring-2 ring-[color-mix(in_srgb,currentColor_18%,transparent)]", className)}
      style={{ background: RAG_VAR[rag], color: RAG_VAR[rag] }}
      aria-hidden
    />
  );
}

export function RagBadge({ rag, label }: { rag: Rag; label?: string }) {
  const { t } = useBoard();
  return (
    <Chip tone={RAG_TONE[rag]} className="h-6 gap-1.5 px-2 text-xs font-medium">
      <RagDot rag={rag} className="size-2 ring-0" />
      {label ?? t.rag[rag]}
    </Chip>
  );
}

const STATUS_TONE: Record<string, Tone> = {
  done: "success",
  accepted: "success",
  received: "success",
  documented: "success",
  agreed: "success",
  addressed: "success",
  closed: "success",
  held: "info",
  active: "info",
  in_progress: "info",
  review: "info",
  confirmed: "info",
  partial: "warning",
  promised: "warning",
  at_risk: "warning",
  disputed: "warning",
  unconfirmed: "warning",
  moved: "neutral",
  blocked: "danger",
  overdue: "danger",
};

export function StatusChip({ status, overdue }: { status: string; overdue?: boolean }) {
  const { t } = useBoard();
  return (
    <Chip tone={overdue ? "danger" : (STATUS_TONE[status] ?? "neutral")}>{t.status_[status] ?? status}</Chip>
  );
}

const SEVERITY_TONE: Record<string, Tone> = { critical: "danger", high: "warning", medium: "info", low: "neutral" };

export function SeverityChip({ severity }: { severity: string }) {
  const { t } = useBoard();
  return <Chip tone={SEVERITY_TONE[severity] ?? "neutral"}>{t.severity_[severity] ?? severity}</Chip>;
}

const PRIORITY_TONE: Record<string, Tone> = { must: "danger", should: "warning", could: "info", tbd: "neutral" };

export function PriorityChip({ priority }: { priority: string }) {
  const { t } = useBoard();
  return <Chip tone={PRIORITY_TONE[priority] ?? "neutral"}>{t.priority_[priority] ?? priority}</Chip>;
}

/** Text that opens the item's traceability panel. */
export function ItemLink({
  collection,
  id,
  children,
  className,
}: {
  collection: Collection;
  id: string;
  children: ReactNode;
  className?: string;
}) {
  const { select } = useBoard();
  return (
    <button
      type="button"
      onClick={(event) => {
        event.stopPropagation();
        select({ collection, id });
      }}
      className={cn(
        "hover:text-foreground decoration-border hover:decoration-foreground cursor-pointer text-left underline underline-offset-2 transition-colors",
        className,
      )}
    >
      {children}
    </button>
  );
}

export function People({ ids, max = 3 }: { ids: string[]; max?: number }) {
  const { people, t } = useBoard();
  if (!ids.length) return <span className="text-subtle-foreground">{t.none}</span>;
  const shown = ids.slice(0, max);
  return (
    <span className="inline-flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5">
      {shown.map((id, i) => (
        <span key={id} className="inline-flex items-center">
          <ItemLink collection="stakeholders" id={id} className="decoration-transparent">
            {people.get(id)?.name ?? id}
          </ItemLink>
          {i < shown.length - 1 && <span className="text-subtle-foreground">,</span>}
        </span>
      ))}
      {ids.length > max && <span className="text-subtle-foreground text-[11px]">+{ids.length - max}</span>}
    </span>
  );
}

export function Areas({ ids }: { ids: string[] }) {
  const { areas, select } = useBoard();
  if (!ids.length) return null;
  return (
    <span className="inline-flex flex-wrap gap-1">
      {ids.map((id) => {
        const area = areas.get(id);
        return (
          <button
            key={id}
            type="button"
            title={area?.name}
            onClick={(event) => {
              event.stopPropagation();
              select({ collection: "areas", id });
            }}
            className="bg-muted text-muted-foreground hover:text-foreground hover:border-foreground/30 tabular inline-flex h-5 cursor-pointer items-center rounded border px-1 font-mono text-[10.5px] leading-none"
          >
            {area?.code ?? id}
          </button>
        );
      })}
    </span>
  );
}

export function Sources({ ids }: { ids: string[] }) {
  const { sources, t, select } = useBoard();
  if (!ids.length) return <span className="text-subtle-foreground">{t.none}</span>;
  return (
    <span className="inline-flex flex-wrap gap-1">
      {ids.map((id) => {
        const source = sources.get(id);
        return (
          <button
            key={id}
            type="button"
            title={source ? `${t.sourceKind_[source.kind]}: ${source.title}` : id}
            onClick={(event) => {
              event.stopPropagation();
              select({ collection: "sources", id });
            }}
            className="text-muted-foreground hover:text-foreground inline-flex max-w-[180px] cursor-pointer items-center gap-1 rounded border px-1 text-[11px] leading-5"
          >
            <FileText className="size-3 shrink-0" />
            <span className="truncate">{source?.title ?? id}</span>
          </button>
        );
      })}
    </span>
  );
}

/** "3" linked items as a small counter that opens the trace panel. */
export function LinkCount({ collection, id, count }: { collection: Collection; id: string; count: number }) {
  const { select } = useBoard();
  if (!count) return <span className="text-subtle-foreground">—</span>;
  return (
    <button
      type="button"
      onClick={(event) => {
        event.stopPropagation();
        select({ collection, id });
      }}
      className="text-muted-foreground hover:text-foreground tabular inline-flex cursor-pointer items-center gap-1 text-xs"
    >
      <Link2 className="size-3" />
      {count}
    </button>
  );
}

export function Bar({ value, total, tone = "var(--success)", className }: { value: number; total: number; tone?: string; className?: string }) {
  const pct = total ? Math.round((value / total) * 100) : 0;
  return (
    <div className={cn("bg-muted h-1.5 w-full overflow-hidden rounded-full", className)} aria-label={`${pct}%`}>
      <div className="h-full rounded-full transition-[width]" style={{ width: `${pct}%`, background: tone }} />
    </div>
  );
}

/** A segmented bar: received / partial / outstanding and the like. */
export function StackBar({ parts, className }: { parts: { value: number; color: string; label: string }[]; className?: string }) {
  const total = parts.reduce((sum, p) => sum + p.value, 0);
  return (
    <div className={cn("bg-muted flex h-2 w-full overflow-hidden rounded-full", className)}>
      {parts.map((p) =>
        p.value ? (
          <div key={p.label} title={`${p.label}: ${p.value}`} style={{ width: `${(p.value / total) * 100}%`, background: p.color }} />
        ) : null,
      )}
    </div>
  );
}

export function Card({ className, children }: { className?: string; children: ReactNode }) {
  return <div className={cn("bg-card rounded-lg border", className)}>{children}</div>;
}

export function Empty({ children }: { children: ReactNode }) {
  return <p className="text-muted-foreground px-3 py-6 text-center text-sm">{children}</p>;
}
