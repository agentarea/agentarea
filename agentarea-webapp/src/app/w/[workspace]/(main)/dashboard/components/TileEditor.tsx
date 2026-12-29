"use client";

import { useRef, useState, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import { Minus, MoreHorizontal, Plus, Sparkles } from "lucide-react";
import type { SidebarPin } from "@/api/client/types.gen";
import FormError from "@/components/FormError";
import { useSidebarPins } from "@/components/SidebarPins/SidebarPinsProvider";
import { TILE_GRID, TILE_SPAN } from "@/components/Tiles/Tile";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import WorkspaceLink from "@/components/WorkspaceLink";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { formatApiError } from "@/lib/api-errors";
import type { TileSize } from "@/lib/apps/mcp/tools";
import { moveTile, putTile, type Arrangement } from "@/lib/dashboard-tiles";
import { cn } from "@/lib/utils";
import { arrangeDashboardAction } from "../actions";

export type EditorTile = {
  key: string;
  pin: SidebarPin;
  size: TileSize;
  title: string;
  /** Whose it is: the platform (an empty id) or an app. */
  group: { id: string; name: string };
  /** What to ask the assistant to have it changed; null when it cannot be. */
  changePrompt: string | null;
  node: ReactNode;
};

const assistant = (prompt: string) =>
  `/workplace?prompt=${encodeURIComponent(prompt)}`;

const same = (a: string[], b: string[]) =>
  a.length === b.length && a.every((key, i) => key === b[i]);

/** The dashboard being arranged: every change is kept as it is made. */
export function TileEditor({
  tiles,
  placed,
  canShare,
}: {
  tiles: EditorTile[];
  placed: Arrangement;
  /** Whether the person may show a tile to every member. */
  canShare: boolean;
}) {
  const t = useTranslations("DashboardPage");
  const router = useWorkspaceRouter();
  const { reload } = useSidebarPins();
  const [now, setNow] = useState(placed);
  const [dragged, setDragged] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  // What the API has, or will once the saves under way are through.
  const kept = useRef(placed);
  const saving = useRef<Promise<boolean>>(Promise.resolve(true));

  const byKey = new Map(tiles.map((tile) => [tile.key, tile]));
  const pins = (keys: string[]) =>
    keys.flatMap((key) => byKey.get(key)?.pin ?? []);

  const save = (next: Arrangement) => {
    const before = kept.current;
    kept.current = next;
    setError(null);
    saving.current = saving.current.then(async () => {
      const failed = await arrangeDashboardAction({
        mine: pins(next.mine),
        shared: same(before.shared, next.shared) ? null : pins(next.shared),
      }).then(
        (result) => result.error,
        (reason: unknown) => reason
      );
      if (failed) {
        console.error("Failed to save the dashboard", failed);
        setError(formatApiError(failed));
      }
      return !failed;
    });
  };
  const change = (next: Arrangement) => {
    setNow(next);
    save(next);
  };

  const order = [...now.shared, ...now.mine];
  const onBoard = new Set(order);
  // Kept in one order in the document and moved by CSS: an iframe that moves
  // in the document loads again.
  const board = tiles.filter((tile) => onBoard.has(tile.key));
  const groups = new Map<string, { name: string; tiles: EditorTile[] }>();
  for (const tile of tiles) {
    if (onBoard.has(tile.key)) continue;
    const group = groups.get(tile.group.id) ?? {
      name: tile.group.name,
      tiles: [],
    };
    group.tiles.push(tile);
    groups.set(tile.group.id, group);
  }

  const step = (key: string, by: 1 | -1) => {
    const list = now.shared.includes(key) ? now.shared : now.mine;
    return list[list.indexOf(key) + by];
  };

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-center gap-2">
        <span className="min-w-0 flex-1">
          {error && <FormError>{error}</FormError>}
        </span>
        <Button
          size="sm"
          onClick={async () => {
            if (!(await saving.current)) return;
            await reload();
            router.push("/dashboard");
          }}
        >
          {t("editDone")}
        </Button>
      </div>

      <div
        className={TILE_GRID}
        onDragOver={(event) => dragged && event.preventDefault()}
        onDrop={(event) => event.preventDefault()}
      >
        {board.map((tile) => {
          const { key } = tile;
          const everyones = now.shared.includes(key);
          const locked = everyones && !canShare;
          const back = step(key, -1);
          const forth = step(key, 1);
          return (
            <div
              key={key}
              style={{ order: order.indexOf(key) }}
              draggable={!locked}
              onDragStart={(event) => {
                event.dataTransfer.effectAllowed = "move";
                event.dataTransfer.setData("text/plain", tile.title);
                setDragged(key);
              }}
              onDragEnter={() => {
                if (dragged && dragged !== key) {
                  setNow(moveTile(now, dragged, key));
                }
              }}
              onDragEnd={() => {
                setDragged(null);
                save(now);
              }}
              className={cn(
                "relative rounded-lg ring-1 ring-border",
                TILE_SPAN[tile.size],
                !locked && "cursor-grab active:cursor-grabbing",
                dragged === key && "opacity-40"
              )}
            >
              <div className="pointer-events-none h-full select-none" inert>
                {tile.node}
              </div>
              {!locked && (
                <>
                  <Button
                    type="button"
                    size="xs"
                    variant="outline"
                    className="absolute -left-2 -top-2 h-6 w-6 rounded-full bg-card p-0"
                    aria-label={t("tileRemove", { title: tile.title })}
                    onClick={() => change(putTile(now, key, null))}
                  >
                    <Minus />
                  </Button>
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button
                        type="button"
                        size="xs"
                        variant="outline"
                        className="absolute right-1.5 top-1.5 w-6 px-0"
                        aria-label={t("tileMenu", { title: tile.title })}
                      >
                        <MoreHorizontal />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem
                        disabled={!back}
                        onSelect={() => change(moveTile(now, key, back))}
                      >
                        {t("tileEarlier")}
                      </DropdownMenuItem>
                      <DropdownMenuItem
                        disabled={!forth}
                        onSelect={() => change(moveTile(now, key, forth))}
                      >
                        {t("tileLater")}
                      </DropdownMenuItem>
                      {canShare && (
                        <DropdownMenuCheckboxItem
                          checked={everyones}
                          onCheckedChange={(on) =>
                            change(putTile(now, key, on ? "shared" : "mine"))
                          }
                        >
                          {t("tileForEveryone")}
                        </DropdownMenuCheckboxItem>
                      )}
                      {tile.changePrompt && (
                        <DropdownMenuItem asChild>
                          <WorkspaceLink href={assistant(tile.changePrompt)}>
                            {t("tileChange")}
                          </WorkspaceLink>
                        </DropdownMenuItem>
                      )}
                    </DropdownMenuContent>
                  </DropdownMenu>
                </>
              )}
            </div>
          );
        })}
      </div>

      <section className="flex flex-col gap-4 border-t border-border pt-5">
        <div className="flex items-center justify-between gap-3">
          <h2 className="text-body font-semibold">{t("tileAdd")}</h2>
          <Button asChild size="sm" variant="outline">
            <WorkspaceLink href={assistant(t("newTilePrompt"))}>
              <Sparkles />
              {t("tileNew")}
            </WorkspaceLink>
          </Button>
        </div>
        {[...groups].map(([id, group]) => (
          <div key={id} className="flex flex-col gap-2">
            <h3 className="text-caption font-medium text-muted-foreground">
              {group.name}
            </h3>
            <div className={TILE_GRID}>
              {group.tiles.map((tile) => (
                <div
                  key={tile.key}
                  className={cn("group relative", TILE_SPAN[tile.size])}
                >
                  <div className="pointer-events-none h-full select-none" inert>
                    {tile.node}
                  </div>
                  <button
                    type="button"
                    aria-label={t("tileAddOne", { title: tile.title })}
                    onClick={() => change(putTile(now, tile.key, "mine"))}
                    className="absolute inset-0 rounded-lg ring-ring transition-shadow hover:ring-2 focus-visible:outline-none focus-visible:ring-2"
                  >
                    <span className="absolute right-1.5 top-1.5 grid h-6 w-6 place-items-center rounded-full bg-primary text-primary-foreground">
                      <Plus className="h-3.5 w-3.5" />
                    </span>
                  </button>
                </div>
              ))}
            </div>
          </div>
        ))}
      </section>
    </div>
  );
}
