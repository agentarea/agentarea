import { Suspense } from "react";
import { HtmlPreview } from "@/components/files/html-preview";
import FormError from "@/components/FormError";
import { formatApiError } from "@/lib/api-errors";
import { readMcpAppUiResource } from "@/lib/apps/mcp/proxy-client";
import type { DashboardTile } from "@/lib/dashboard-tiles";
import { Tile, TileSkeleton } from "./Tile";

type AppView = NonNullable<Extract<DashboardTile, { kind: "app" }>["view"]>;

async function AppScreen({
  instanceId,
  title,
  view,
}: {
  instanceId: string;
  title: string;
  view: AppView;
}) {
  const { html, error } = await readMcpAppUiResource(instanceId, view.uri).then(
    (resource) => ({ html: resource.html, error: null }),
    (reason: unknown) => {
      console.error("Failed to read a tile", instanceId, view.uri, reason);
      return { html: null, error: formatApiError(reason) };
    }
  );
  return html === null ? (
    <FormError className="m-3 w-auto">{error}</FormError>
  ) : (
    <HtmlPreview html={html} title={title} app={view.page} compact />
  );
}

/** A tile of an app, or the name of a page or of an app that has none. */
export function AppTile({
  tile,
  note,
}: {
  tile: Exclude<DashboardTile, { kind: "block" }>;
  note?: string;
}) {
  const view = tile.kind === "app" ? tile.view : undefined;
  return (
    <Tile title={tile.title} href={tile.url} note={note}>
      {tile.kind === "app" && view && (
        <Suspense fallback={<TileSkeleton />}>
          <AppScreen
            instanceId={tile.app.instanceId}
            title={tile.title}
            view={view}
          />
        </Suspense>
      )}
      {tile.kind === "app" && !view && (
        <p className="line-clamp-5 px-3.5 text-compact">
          {tile.app.description}
        </p>
      )}
    </Tile>
  );
}
