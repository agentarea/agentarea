import type { App } from "@modelcontextprotocol/ext-apps";
import type { Health } from "@shared/health";
import type { Collection, Project, Rag, Source } from "@shared/model";
import { TraceIndex, type ItemRef } from "@shared/trace";
import { createContext, useContext, useMemo, type ReactNode } from "react";
import { STRINGS, type Strings } from "./i18n";

type ById<T> = Map<string, T>;
const byId = <T extends { id: string }>(items: T[]): ById<T> => new Map(items.map((item) => [item.id, item]));

/** Everything a tab needs: the project, lookups by id, links, strings, and how to open things. */
export type Board = {
  project: Project;
  health: Health;
  t: Strings;
  locale: string;
  index: TraceIndex;
  people: ById<Project["stakeholders"][number]>;
  areas: ById<Project["areas"][number]>;
  sources: ById<Source>;
  meetings: ById<Project["meetings"][number]>;
  problems: ById<Project["problems"][number]>;
  requirements: ById<Project["requirements"][number]>;
  phases: ById<Project["phases"][number]>;
  tasks: ById<Project["tasks"][number]>;
  select: (ref: ItemRef) => void;
  openSource: (source: Source) => void;
  canOpen: (source: Source) => boolean;
};

const BoardContext = createContext<Board | null>(null);

export function BoardProvider({
  project,
  health,
  app,
  onSelect,
  children,
}: {
  project: Project;
  health: Health;
  app: App | null;
  onSelect: (ref: ItemRef) => void;
  children: ReactNode;
}) {
  const value = useMemo<Board>(() => {
    const canOpen = (source: Source) => Boolean(source.url);
    return {
      project,
      health,
      t: STRINGS[project.locale],
      locale: project.locale === "ru" ? "ru-RU" : "en-GB",
      index: new TraceIndex(project),
      people: byId(project.stakeholders),
      areas: byId(project.areas),
      sources: byId(project.sources),
      meetings: byId(project.meetings),
      problems: byId(project.problems),
      requirements: byId(project.requirements),
      phases: byId(project.phases),
      tasks: byId(project.tasks),
      select: onSelect,
      canOpen,
      openSource: (source) => {
        if (app && source.url) void app.openLink({ url: source.url });
      },
    };
  }, [project, health, app, onSelect]);
  return <BoardContext.Provider value={value}>{children}</BoardContext.Provider>;
}

export function useBoard(): Board {
  const board = useContext(BoardContext);
  if (!board) throw new Error("useBoard outside BoardProvider");
  return board;
}

/** "4 Dec" / "4 дек." */
export function shortDate(date: string, locale: string): string {
  return new Date(`${date}T00:00:00Z`).toLocaleDateString(locale, { day: "numeric", month: "short", timeZone: "UTC" });
}

/** "Fri 4 Dec" / "пт, 4 дек." */
export function dayDate(date: string, locale: string): string {
  return new Date(`${date}T00:00:00Z`).toLocaleDateString(locale, {
    weekday: "short",
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  });
}

export const RAG_TONE: Record<Rag, "success" | "warning" | "danger"> = {
  green: "success",
  amber: "warning",
  red: "danger",
};

export const RAG_VAR: Record<Rag, string> = {
  green: "var(--success)",
  amber: "var(--warning)",
  red: "var(--danger)",
};

/** A text filter over any of an item's fields. */
export function matches(query: string, ...fields: (string | undefined)[]): boolean {
  const q = query.trim().toLowerCase();
  if (!q) return true;
  return fields.some((f) => f?.toLowerCase().includes(q));
}

export type { Collection, ItemRef };
