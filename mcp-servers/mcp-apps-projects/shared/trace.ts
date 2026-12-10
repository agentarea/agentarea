import { COLLECTION_NAMES, refsOf, type Collection, type Project } from "./model.ts";

export const TABS = [
  "overview",
  "plan",
  "calendar",
  "meetings",
  "artifacts",
  "stakeholders",
  "problems",
  "requirements",
  "trace",
  "raid",
] as const;
export type Tab = (typeof TABS)[number];

export type ItemRef = { collection: Collection; id: string };

/** Any item's display name: its name, title or code. */
export function labelOf(item: Record<string, unknown>): string {
  return String(item.title ?? item.name ?? item.code ?? item.id);
}

/** Finds an item by id in any collection. Ids are unique within a collection; the first match wins across them. */
export function findItem(project: Project, id: string): (ItemRef & { item: Record<string, unknown> }) | null {
  for (const collection of COLLECTION_NAMES) {
    const item = (project[collection] as Record<string, unknown>[]).find((x) => x.id === id);
    if (item) return { collection, id, item };
  }
  return null;
}

/**
 * Everything linked to one item, in both directions: what it points at (a
 * problem's sources and the people who raised it) and what points at it (the
 * requirements that answer the problem). Meetings stand in for their own
 * sources, so a requirement recorded in a protocol leads to the interview too.
 */
export class TraceIndex {
  readonly #links = new Map<string, Set<string>>();

  constructor(readonly project: Project) {
    const key = (c: Collection, id: string) => `${c}:${id}`;
    const link = (a: string, b: string) => {
      if (!this.#links.has(a)) this.#links.set(a, new Set());
      if (!this.#links.has(b)) this.#links.set(b, new Set());
      this.#links.get(a)!.add(b);
      this.#links.get(b)!.add(a);
    };
    const meetingOfSource = new Map<string, string>();
    for (const s of project.sources) if (s.meetingId) meetingOfSource.set(s.id, s.meetingId);
    for (const m of project.meetings) for (const s of m.sourceIds) meetingOfSource.set(s, m.id);
    for (const ref of refsOf(project)) {
      link(key(ref.from, ref.fromId), key(ref.to, ref.toId));
      if (ref.to === "sources" && ref.from !== "meetings") {
        const meeting = meetingOfSource.get(ref.toId);
        if (meeting) link(key(ref.from, ref.fromId), key("meetings", meeting));
      }
    }
  }

  /** Items linked to `ref`, grouped by collection. */
  neighbours(ref: ItemRef): Map<Collection, string[]> {
    const grouped = new Map<Collection, string[]>();
    for (const k of this.#links.get(`${ref.collection}:${ref.id}`) ?? []) {
      const [collection, ...rest] = k.split(":") as [Collection, ...string[]];
      const id = rest.join(":");
      grouped.set(collection, [...(grouped.get(collection) ?? []), id]);
    }
    return grouped;
  }

  /** Ids in `collection` linked to `ref`. */
  linked(ref: ItemRef, collection: Collection): string[] {
    return this.neighbours(ref).get(collection) ?? [];
  }
}
