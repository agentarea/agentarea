import { AppWindow, ArrowUpRight, PanelsTopLeft } from "lucide-react";
import { readMcpInstance } from "@/app/w/[workspace]/(main)/connections/connection-item";
import { HtmlPreview } from "@/components/files/html-preview";
import FormError from "@/components/FormError";
import { SectionCard } from "@/components/Overview/OverviewCard";
import Link from "@/components/WorkspaceLink";
import { WorkspaceScope } from "@/hooks/useWorkspaceNavigation";
import { getConnectionIn, getPins } from "@/lib/api-dashboard";
import { formatApiError } from "@/lib/api-errors";
import { readMcpAppUiResource } from "@/lib/apps/mcp/proxy-client";
import {
  mcpAppEntries,
  type McpAppEntry,
  type McpAppInstance,
} from "@/lib/apps/mcp/tools";
import {
  pinnedItems,
  pinsOf,
  tileOf,
  type PinnedItem,
  type PinPlace,
} from "@/lib/sidebarPins";
import { cn } from "@/lib/utils";
import type { Workspace } from "@/lib/workspaces";

type Tile = {
  item: PinnedItem;
  /** The workspace it is of, when the page shows several or none of its own. */
  workspace?: Workspace;
  name: string;
  view: {
    instanceId: string;
    version: string;
    tall: boolean;
    html: string | null;
    error: string | null;
  } | null;
};

async function tilesOf(
  place: PinPlace,
  workspace?: Workspace
): Promise<Tile[]> {
  const [mine, shared] = await Promise.all([
    getPins("mine", workspace?.slug),
    getPins("shared", workspace?.slug),
  ]);
  if (!mine.data || !shared.data) {
    throw new Error(formatApiError(mine.error ?? shared.error));
  }
  const pins = pinsOf(place, shared.data.pins, mine.data.pins);
  const ids = new Set(
    pins.flatMap((pin) => (pin.kind === "app" ? [pin.ref.split("/")[0]] : []))
  );
  const instances = await Promise.all(
    [...ids].map(async (id): Promise<McpAppInstance[]> => {
      const { data, error, status } = await getConnectionIn(
        id,
        workspace?.slug
      );
      const instance = data && readMcpInstance(data);
      if (instance) return [instance];
      // Gone, or not theirs: it is not shown to them.
      if (status !== 404 && status !== 403) {
        console.error("Failed to read a pinned app", id, error);
      }
      return [];
    })
  );
  const apps = mcpAppEntries(instances.flat());
  const byRef = new Map<string, McpAppEntry>(
    apps.map((app) => [`${app.instanceId}/${app.toolName}`, app])
  );
  return Promise.all(
    pinnedItems(pins, apps).map(async (item): Promise<Tile> => {
      const app = item.kind === "app" ? byRef.get(item.ref) : undefined;
      const tile = app && tileOf(app);
      const name =
        app && !app.standalone && app.pageVersion
          ? `${app.instanceName}: ${item.title}`
          : item.title;
      if (!app || !tile) return { item, workspace, name, view: null };
      const { html, error } = await readMcpAppUiResource(
        app.instanceId,
        tile.uri
      ).then(
        (resource) => ({ html: resource.html, error: null }),
        (reason: unknown) => {
          console.error("Failed to read a pinned app's view", item.ref, reason);
          return { html: null, error: formatApiError(reason) };
        }
      );
      return {
        item,
        workspace,
        name,
        view: {
          instanceId: app.instanceId,
          version: tile.version,
          tall: tile.tall,
          html,
          error,
        },
      };
    })
  );
}

function PinnedTile({
  tile: { item, workspace, name, view },
  named,
}: {
  tile: Tile;
  /** Whether to say whose it is. */
  named: boolean;
}) {
  const Icon = item.kind === "page" ? PanelsTopLeft : AppWindow;
  const card = (
    <SectionCard className={view?.tall ? "md:col-span-2" : undefined}>
      <Link
        href={item.url}
        className="group flex items-center gap-2 px-[15px] py-[9px] text-compact font-semibold"
      >
        <Icon className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
        <span className="truncate">{name}</span>
        {named && workspace && workspace.name !== name && (
          <span className="truncate text-caption font-normal text-muted-foreground">
            {workspace.name}
          </span>
        )}
        <ArrowUpRight className="ml-auto h-3.5 w-3.5 shrink-0 text-muted-foreground opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100" />
      </Link>
      {view && (
        <div
          className={cn(
            "border-t border-border/60",
            view.tall ? "h-[420px]" : "h-[180px]"
          )}
        >
          {view.html !== null ? (
            <HtmlPreview
              html={view.html}
              title={name}
              app={{ id: view.instanceId, version: view.version }}
              compact={!view.tall}
            />
          ) : (
            <FormError className="m-3 w-auto">{view.error}</FormError>
          )}
        </div>
      )}
    </SectionCard>
  );
  return workspace ? (
    <WorkspaceScope slug={workspace.slug}>{card}</WorkspaceScope>
  ) : (
    card
  );
}

/**
 * What is pinned to a dashboard: the caller's own pins and those for everyone.
 * An app shows its small view, anything else its name. `workspaces` are whose
 * pins to show when the page is not inside one.
 */
export async function PinnedTiles({
  place,
  workspaces,
  className,
}: {
  place: PinPlace;
  workspaces?: Workspace[];
  className?: string;
}) {
  const tiles = (
    await Promise.all(
      (workspaces ?? [undefined]).map((workspace) =>
        tilesOf(place, workspace).catch((error: unknown) => {
          console.error(
            "Failed to read what is pinned",
            workspace?.slug,
            error
          );
          return [];
        })
      )
    )
  ).flat();
  if (tiles.length === 0) return null;
  return (
    <div
      className={cn(
        "grid grid-cols-1 items-start gap-3 md:grid-cols-2 xl:grid-cols-3",
        className
      )}
    >
      {tiles.map((tile) => (
        <PinnedTile
          key={`${tile.workspace?.id ?? ""}/${tile.item.kind}/${tile.item.ref}`}
          tile={tile}
          named={(workspaces?.length ?? 0) > 1}
        />
      ))}
    </div>
  );
}
