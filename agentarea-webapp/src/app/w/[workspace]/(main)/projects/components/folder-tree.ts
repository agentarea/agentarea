/** The folders list: each subfolder under its parent, the busiest first. */

export interface FolderLike {
  id: string;
  name: string;
  description: string | null;
  parent_project_id: string | null;
  last_activity_at?: string | null;
}

export interface FolderRow<T extends FolderLike> {
  folder: T;
  depth: number;
  /** The newest change in the folder or any folder under it. */
  activity: string | null;
  children: number;
}

const newer = (a: string | null, b: string | null) =>
  !a ? b : !b ? a : a > b ? a : b;

export function folderRows<T extends FolderLike>(
  folders: T[],
  query = ""
): FolderRow<T>[] {
  const byId = new Map(folders.map((f) => [f.id, f]));
  const kids = new Map<string | null, T[]>();
  for (const f of folders) {
    const parent =
      f.parent_project_id && byId.has(f.parent_project_id)
        ? f.parent_project_id
        : null;
    kids.set(parent, [...(kids.get(parent) ?? []), f]);
  }

  const needle = query.trim().toLowerCase();
  const matches = (f: T) =>
    !needle ||
    f.name.toLowerCase().includes(needle) ||
    (f.description ?? "").toLowerCase().includes(needle);

  const activity = new Map<string, string | null>();
  const shown = new Map<string, boolean>();
  const visit = (f: T): void => {
    let at = f.last_activity_at ?? null;
    let any = matches(f);
    for (const child of kids.get(f.id) ?? []) {
      visit(child);
      at = newer(at, activity.get(child.id) ?? null);
      any = any || (shown.get(child.id) ?? false);
    }
    activity.set(f.id, at);
    shown.set(f.id, any);
  };
  const roots = kids.get(null) ?? [];
  roots.forEach(visit);

  const order = (list: T[]) =>
    [...list].sort(
      (a, b) =>
        (activity.get(b.id) ?? "").localeCompare(activity.get(a.id) ?? "") ||
        a.name.localeCompare(b.name)
    );

  const rows: FolderRow<T>[] = [];
  const emit = (f: T, depth: number) => {
    if (!shown.get(f.id)) return;
    const children = kids.get(f.id) ?? [];
    rows.push({
      folder: f,
      depth,
      activity: activity.get(f.id) ?? null,
      children: children.length,
    });
    order(children).forEach((child) => emit(child, depth + 1));
  };
  order(roots).forEach((root) => emit(root, 0));
  return rows;
}

/** The rows left once the folders in `collapsed` hide what is under them. */
export function visibleFolderRows<R extends { id: string; depth: number }>(
  rows: R[],
  collapsed: ReadonlySet<string>
): R[] {
  const out: R[] = [];
  let hideBelow: number | null = null;
  for (const row of rows) {
    if (hideBelow !== null && row.depth > hideBelow) continue;
    hideBelow = collapsed.has(row.id) ? row.depth : null;
    out.push(row);
  }
  return out;
}
