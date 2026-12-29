"use client";

import { useTranslations } from "next-intl";
import { ArrowUpRight, ChevronRight } from "lucide-react";
import CopyContentsButton from "@/components/CopyContentsButton";
import EventTime from "@/components/EventTime";
import FormError from "@/components/FormError";
import { Button } from "@/components/ui/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import WorkspaceLink from "@/components/WorkspaceLink";
import { WORKSPACE_SOURCE, type PageConnection } from "@/lib/pages/live-page";
import { recordsOf, type PageReadRecord } from "@/lib/pages/page-reads";

/** The connection whose records are open, and which of its tools; null for all. */
export type OpenSource = { connector: string; tool: string | null };

const CODE_CLASS =
  "max-h-56 overflow-auto whitespace-pre-wrap break-words rounded-md border border-border bg-background/70 px-2.5 py-1.5 font-mono text-caption";
const MAX_ROWS = 50;
const MAX_TEXT = 4_000;

const plain = (value: unknown): string =>
  typeof value === "string" ? value : (JSON.stringify(value, null, 2) ?? "");

/** The line under a live page: the connections it reads, each opens its records. */
export function PageSourcesLine({
  connections,
  reads,
  onOpen,
}: {
  connections: PageConnection[];
  reads: PageReadRecord[];
  onOpen: (source: OpenSource) => void;
}) {
  const t = useTranslations("FilesPage");
  const waitsFor = connections.filter(({ declared }) =>
    reads.some((read) => read.connector === declared && read.done === null)
  );
  const read = connections.filter(({ declared }) =>
    reads.some((each) => each.connector === declared)
  );
  if (read.length === 0) return null;
  const oldest = Math.min(...reads.map(({ done }) => done?.at ?? Infinity));
  return (
    <div className="flex shrink-0 items-center gap-1 overflow-x-auto whitespace-nowrap border-t border-border bg-card px-3 py-1 text-caption text-muted-foreground">
      <span role="status">
        {waitsFor.length > 0 ? t("sourcesReading") : t("sources")}
      </span>
      {(waitsFor.length > 0 ? waitsFor : read).map(({ declared, name }) => (
        <Button
          key={declared}
          size="xs"
          variant="ghost"
          onClick={() => onOpen({ connector: declared, tool: null })}
        >
          {name}
        </Button>
      ))}
      {waitsFor.length === 0 && Number.isFinite(oldest) && (
        <span className="ml-auto pl-3">
          {t("sourcesReadAt")}{" "}
          <EventTime value={new Date(oldest).toISOString()} style="time" />
        </span>
      )}
    </div>
  );
}

/** What a live page got from one of its connections: the records themselves. */
export function PageSourcePanel({
  connections,
  reads,
  source,
  onClose,
}: {
  connections: PageConnection[];
  reads: PageReadRecord[];
  source: OpenSource | null;
  onClose: () => void;
}) {
  const t = useTranslations("FilesPage");
  const connection = connections.find((c) => c.declared === source?.connector);
  const shown = reads.filter(
    (read) =>
      read.connector === source?.connector &&
      (!source.tool || read.tool === source.tool)
  );
  return (
    <Sheet
      open={source !== null}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <SheetContent
        aria-describedby={undefined}
        side="right"
        className="flex flex-col gap-0 overflow-hidden p-0 sm:max-w-[720px]"
      >
        <div className="flex items-center gap-3 border-b border-border py-3 pl-4 pr-10">
          <SheetTitle>{connection?.name ?? source?.connector}</SheetTitle>
          {connection && connection.id !== WORKSPACE_SOURCE && (
            <Button asChild size="xs" variant="ghost">
              <WorkspaceLink
                href={`/connections/${encodeURIComponent(connection.id)}`}
              >
                {t("sourceConnection")}
                <ArrowUpRight />
              </WorkspaceLink>
            </Button>
          )}
        </div>
        <div className="min-h-0 flex-1 space-y-6 overflow-y-auto p-4">
          {shown.length === 0 && (
            <p className="text-body text-muted-foreground">
              {t("sourceNotRead")}
            </p>
          )}
          {shown.map((read) => (
            <SourceRead key={read.id} read={read} />
          ))}
        </div>
      </SheetContent>
    </Sheet>
  );
}

function SourceRead({ read: { tool, args, done } }: { read: PageReadRecord }) {
  const t = useTranslations("FilesPage");
  if (done === null) {
    return (
      <p className="text-body text-muted-foreground">{t("sourcesReading")}</p>
    );
  }
  const { at, answer } = done;
  const records = answer.ok ? recordsOf(answer.data) : null;
  return (
    <section className="space-y-2">
      <div className="flex items-center gap-2 text-caption text-muted-foreground">
        {records && <span>{t("csvRows", { count: records.length })}</span>}
        <EventTime value={new Date(at).toISOString()} style="time" />
        {answer.ok && <CopyContentsButton text={plain(answer.data)} />}
      </div>
      {!answer.ok ? (
        <FormError>{answer.error}</FormError>
      ) : records ? (
        <Records records={records} />
      ) : (
        <pre className={CODE_CLASS}>
          {plain(answer.data).slice(0, MAX_TEXT)}
        </pre>
      )}
      <Collapsible>
        <CollapsibleTrigger className="group flex items-center gap-1 text-caption text-muted-foreground hover:text-foreground">
          <ChevronRight className="h-3.5 w-3.5 transition-transform group-data-[state=open]:rotate-90" />
          {t("sourceRequest")}
        </CollapsibleTrigger>
        <CollapsibleContent className="space-y-1.5 pt-2">
          <pre className={CODE_CLASS}>{tool}</pre>
          {Object.entries(args).map(([name, value]) => (
            <pre key={name} className={CODE_CLASS}>
              <span className="text-muted-foreground">{name}: </span>
              {plain(value)}
            </pre>
          ))}
        </CollapsibleContent>
      </Collapsible>
    </section>
  );
}

function Records({ records }: { records: Record<string, unknown>[] }) {
  const t = useTranslations("FilesPage");
  const shown = records.slice(0, MAX_ROWS);
  const columns = [...new Set(shown.flatMap((row) => Object.keys(row)))];
  return (
    <>
      <Table>
        <TableHeader>
          <TableRow>
            {columns.map((name) => (
              <TableHead key={name} className="h-8 whitespace-nowrap">
                {name}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {shown.map((row, index) => (
            <TableRow key={index}>
              {columns.map((name) => (
                <TableCell
                  key={name}
                  className="max-w-[260px] truncate whitespace-nowrap py-1.5"
                >
                  {plain(row[name] ?? "").slice(0, 200)}
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {records.length > MAX_ROWS && (
        <p className="text-caption text-muted-foreground">
          {t("csvTruncated", { count: MAX_ROWS })}
        </p>
      )}
    </>
  );
}
