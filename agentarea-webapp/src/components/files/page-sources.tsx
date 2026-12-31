"use client";

import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { ArrowUpRight, ChevronRight } from "lucide-react";
import { AgentAreaMark } from "@/components/AgentAreaMark";
import CopyContentsButton from "@/components/CopyContentsButton";
import EntityMark from "@/components/EntityMark";
import EventTime from "@/components/EventTime";
import FormError from "@/components/FormError";
import { Button } from "@/components/ui/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { Hint } from "@/components/ui/hint";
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
import { useWorkspaceSlug } from "@/hooks/useWorkspaceNavigation";
import { nameInitials, type EntityIdentity } from "@/lib/entity-identity";
import { WORKSPACE_SOURCE, type PageConnection } from "@/lib/pages/live-page";
import {
  recordsOf,
  sourceState,
  type PageReadRecord,
} from "@/lib/pages/page-reads";
import { cn } from "@/lib/utils";
import { WORKSPACE_REFERENCE_HEADER } from "@/lib/workspaces";

/** The connection whose records are open, and which of its tools; null for all. */
export type OpenSource = { connector: string; tool: string | null };

const CODE_CLASS =
  "max-h-56 overflow-auto whitespace-pre-wrap break-words rounded-md border border-border bg-background/70 px-2.5 py-1.5 font-mono text-caption";
const MAX_ROWS = 50;
const MAX_TEXT = 4_000;

const plain = (value: unknown): string =>
  typeof value === "string" ? value : (JSON.stringify(value, null, 2) ?? "");

/** What a page declared about a connection, and which one it turned out to be. */
export type PageSource = {
  declared: string;
  why?: string;
  /** Null when the viewer has no such connection. */
  connection: PageConnection | null;
};

/** Logos asked for in this tab, by workspace and connection. */
const marks = new Map<string, Promise<EntityIdentity | null>>();

function markOf(
  id: string,
  workspace: string | null
): Promise<EntityIdentity | null> {
  const key = `${workspace}/${id}`;
  const kept = marks.get(key);
  if (kept) return kept;
  const asked = fetch(`/api/pages/mark?id=${encodeURIComponent(id)}`, {
    headers: workspace ? { [WORKSPACE_REFERENCE_HEADER]: workspace } : {},
  })
    .then(async (response) => {
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      return (await response.json()) as EntityIdentity;
    })
    .catch((error: unknown) => {
      // The name still says what it is.
      console.error(`The logo of connection ${id} could not be read`, error);
      marks.delete(key);
      return null;
    });
  marks.set(key, asked);
  return asked;
}

/** The logo of a connection, the letters of its name until it is known. */
function SourceMark({
  source: { declared, connection },
  className,
}: {
  source: PageSource;
  className: string;
}) {
  const workspace = useWorkspaceSlug();
  const id = connection?.id ?? null;
  const own = id === WORKSPACE_SOURCE;
  const [identity, setIdentity] = useState<EntityIdentity | null>(null);
  useEffect(() => {
    if (id === null || own) return;
    let disposed = false;
    void markOf(id, workspace).then((found) => {
      if (!disposed) setIdentity(found);
    });
    return () => {
      disposed = true;
    };
  }, [id, own, workspace]);
  if (own) {
    return (
      <AgentAreaMark className={cn("shrink-0 p-[2px] text-link", className)} />
    );
  }
  return (
    <EntityMark
      identity={
        identity ?? {
          kind: "mcp",
          sources: [],
          initials: nameInitials(connection?.name ?? declared),
        }
      }
      // Every unbranded server would wear the same mark.
      brandFallback={false}
      className={cn("shrink-0", className)}
    />
  );
}

const readsOf = (reads: PageReadRecord[], { declared }: PageSource) =>
  reads.filter(({ connector }) => connector === declared);

/** Beside a live page: every connection it is made from, each opens its records. */
export function PageSourcesRail({
  sources,
  reads,
  onOpen,
}: {
  sources: PageSource[];
  reads: PageReadRecord[];
  onOpen: (source: OpenSource) => void;
}) {
  const t = useTranslations("FilesPage");
  return (
    <aside
      aria-label={t("madeFrom")}
      className="hidden w-60 shrink-0 flex-col gap-1 overflow-y-auto border-l border-border bg-card p-2 xl:flex"
    >
      <h2 className="px-2 pb-1 pt-1.5 text-caption text-muted-foreground">
        {t("madeFrom")}
      </h2>
      {sources.map((source) => {
        const { declared, why, connection } = source;
        const own = readsOf(reads, source);
        const elsewhere =
          connection !== null && reads.length > 0 && own.length === 0;
        return (
          <button
            key={declared}
            type="button"
            disabled={connection === null}
            onClick={() => onOpen({ connector: declared, tool: null })}
            className={cn(
              "flex w-full items-start gap-2.5 rounded-md p-2 text-left outline-none enabled:hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-ring",
              elsewhere && "opacity-55"
            )}
          >
            <SourceMark
              source={source}
              className="h-7 w-7 rounded-md text-[10px]"
            />
            <span className="min-w-0 flex-1">
              <span className="block truncate text-control text-foreground">
                {connection?.name ?? declared}
              </span>
              {why && (
                <span className="block text-caption text-muted-foreground">
                  {why}
                </span>
              )}
              <span className="mt-0.5 block text-caption text-muted-foreground">
                {connection === null ? (
                  <span className="text-destructive">
                    {t("sourceNotConnected")}
                  </span>
                ) : elsewhere ? (
                  t("sourceElsewhere")
                ) : (
                  <SourceStatus reads={own} />
                )}
              </span>
            </span>
          </button>
        );
      })}
    </aside>
  );
}

function SourceStatus({ reads }: { reads: PageReadRecord[] }) {
  const t = useTranslations("FilesPage");
  const state = sourceState(reads);
  switch (state.kind) {
    case "none":
      return null;
    case "reading":
      return t("sourceReading");
    case "failed":
      return <span className="text-destructive">{t("sourceFailed")}</span>;
    case "read":
      return (
        <>
          <EventTime value={new Date(state.at).toISOString()} style="time" />
          {state.records > 0 && ` · ${t("csvRows", { count: state.records })}`}
        </>
      );
  }
}

/** Under a live page where the rail has no room: what this screen reads. */
export function PageSourcesLine({
  sources,
  reads,
  onOpen,
}: {
  sources: PageSource[];
  reads: PageReadRecord[];
  onOpen: (source: OpenSource) => void;
}) {
  const t = useTranslations("FilesPage");
  const waitsFor = sources.filter((source) =>
    readsOf(reads, source).some(({ done }) => done === null)
  );
  const read = sources.filter((source) => readsOf(reads, source).length > 0);
  if (read.length === 0) return null;
  const oldest = Math.min(...reads.map(({ done }) => done?.at ?? Infinity));
  return (
    <div className="flex shrink-0 items-center gap-1 overflow-x-auto whitespace-nowrap border-t border-border bg-card px-3 py-1 text-caption text-muted-foreground xl:hidden">
      <span role="status">
        {waitsFor.length > 0 ? t("sourcesReading") : t("sources")}
      </span>
      {(waitsFor.length > 0 ? waitsFor : read).map((source) => (
        <Button
          key={source.declared}
          size="xs"
          variant="ghost"
          onClick={() => onOpen({ connector: source.declared, tool: null })}
        >
          <SourceMark
            source={source}
            className="h-4 w-4 rounded-[3px] text-[8px]"
          />
          {source.connection?.name ?? source.declared}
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

/** In the corner of a tile, beside its title: the logos of what it reads. */
export function PageSourceMarks({
  sources,
  reads,
  onOpen,
}: {
  sources: PageSource[];
  reads: PageReadRecord[];
  onOpen: (source: OpenSource) => void;
}) {
  return (
    <div className="absolute -top-[26px] right-3 z-10 flex gap-1">
      {sources
        .filter((source) => readsOf(reads, source).length > 0)
        .map((source) => {
          const name = source.connection?.name ?? source.declared;
          return (
            <Hint key={source.declared} label={name}>
              <button
                type="button"
                aria-label={name}
                onClick={() =>
                  onOpen({ connector: source.declared, tool: null })
                }
                className="flex rounded-[4px] outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <SourceMark
                  source={source}
                  className="h-4 w-4 rounded-[3px] text-[8px]"
                />
              </button>
            </Hint>
          );
        })}
    </div>
  );
}

/** What a live page got from one of its connections: the records themselves. */
export function PageSourcePanel({
  sources,
  reads,
  source,
  onClose,
}: {
  sources: PageSource[];
  reads: PageReadRecord[];
  source: OpenSource | null;
  onClose: () => void;
}) {
  const t = useTranslations("FilesPage");
  const opened = sources.find((each) => each.declared === source?.connector);
  const connection = opened?.connection;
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
          {opened && (
            <SourceMark
              source={opened}
              className="h-6 w-6 rounded-md text-[9px]"
            />
          )}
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
