/** An app as a person pins it: its connection and its tool. */
export type PinnableApp = {
  instanceId: string;
  toolName: string;
  title?: string;
};

/** A pinned app as the sidebar draws it. */
export type PinnedApp = { ref: string; title: string; url: string };

/** How the API names a pinned app: "<connection id>/<tool name>". */
export function appPinRef(app: PinnableApp): string {
  return `${app.instanceId}/${app.toolName}`;
}

/** The pinned apps that still exist, in the order they were pinned. */
export function pinnedApps(
  refs: readonly string[],
  apps: readonly PinnableApp[]
): PinnedApp[] {
  const byRef = new Map(apps.map((app) => [appPinRef(app), app]));
  return refs.flatMap((ref) => {
    const app = byRef.get(ref);
    if (!app) return [];
    return [
      {
        ref,
        title: app.title || app.toolName,
        url: `/apps/${encodeURIComponent(app.instanceId)}/${encodeURIComponent(app.toolName)}`,
      },
    ];
  });
}

/** Pins ref at the end, or unpins it if it is pinned. */
export function togglePin(refs: readonly string[], ref: string): string[] {
  return refs.includes(ref) ? refs.filter((r) => r !== ref) : [...refs, ref];
}
