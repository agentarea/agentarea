/** One row per person on a folder's access list.
 *
 * A person can reach a folder several ways at once: a role on it, one on a
 * folder above it, one on the whole workspace. They hold the strongest of
 * them, so that is the row shown; on a tie the role given here wins, then
 * the nearer source, since that is the one this page can change. */

interface PermissionLike {
  inherited: boolean;
  inherited_from: { type: "folder" | "workspace" } | null;
  role: "viewer" | "editor" | "manager";
  subject: { id: string | null; email: string | null };
}

const STRENGTH = { viewer: 0, editor: 1, manager: 2 } as const;

function nearness(p: PermissionLike): number {
  if (!p.inherited) return 2;
  return p.inherited_from?.type === "folder" ? 1 : 0;
}

export function accessRows<P extends PermissionLike>(permissions: P[]): P[] {
  const best = new Map<string, P>();
  const order: string[] = [];
  for (const p of permissions) {
    const key = p.subject.id ?? p.subject.email ?? "";
    const held = best.get(key);
    if (!held) {
      order.push(key);
      best.set(key, p);
      continue;
    }
    const stronger =
      STRENGTH[p.role] - STRENGTH[held.role] || nearness(p) - nearness(held);
    if (stronger > 0) best.set(key, p);
  }
  return order.map((key) => best.get(key) as P);
}
