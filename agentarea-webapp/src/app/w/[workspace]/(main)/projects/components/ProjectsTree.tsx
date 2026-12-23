"use client";

import { useEffect, useState, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import { ChevronRight } from "lucide-react";
import Table from "@/components/Table/Table";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import { deterministicHue } from "@/lib/avatar-hue";
import { ENTITY_ICONS } from "@/lib/entity-icons";
import { cn } from "@/lib/utils";
import { visibleFolderRows } from "./folder-tree";

const ProjectIcon = ENTITY_ICONS.project;
const STORAGE_KEY = "projects.collapsed";

export interface FolderTreeRow {
  id: string;
  name: string;
  description: string | null;
  depth: number;
  children: number;
  /** When it last changed, already worded for the viewer. */
  activity: string | null;
}

function readCollapsed(): Set<string> {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    return new Set(raw ? (JSON.parse(raw) as string[]) : []);
  } catch {
    return new Set();
  }
}

function saveCollapsed(ids: Set<string>) {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify([...ids]));
  } catch {
    // Remembering the fold is a convenience; the list works without it.
  }
}

/** A cell's content that folds to nothing with its row. */
function Fold({ open, children }: { open: boolean; children: ReactNode }) {
  return (
    <div
      className={cn(
        "grid transition-[grid-template-rows,opacity] duration-200 ease-out motion-reduce:transition-none",
        open ? "grid-rows-[1fr] opacity-100" : "grid-rows-[0fr] opacity-0"
      )}
    >
      <div className="min-h-0 overflow-hidden">{children}</div>
    </div>
  );
}

/**
 * The folders as a tree whose branches fold; the fold is remembered here. A
 * search unfolds everything, so what it found is never hidden.
 */
export default function ProjectsTree({
  rows,
  searching,
}: {
  rows: FolderTreeRow[];
  searching: boolean;
}) {
  const t = useTranslations("ProjectsPage");
  const [stored, setCollapsed] = useState<Set<string>>(new Set());
  useEffect(() => setCollapsed(readCollapsed()), []);
  const collapsed = searching ? new Set<string>() : stored;

  const toggle = (id: string) =>
    setCollapsed((current) => {
      const next = new Set(current);
      if (!next.delete(id)) next.add(id);
      saveCollapsed(next);
      return next;
    });

  // Every row stays mounted so a branch folds in and out rather than jumping.
  const shown = new Set(
    visibleFolderRows(rows, collapsed).map((row) => row.id)
  );

  const columns = [
    {
      header: t("columns.project"),
      accessor: "name",
      render: (name: string, row: FolderTreeRow) => {
        const open = !collapsed.has(row.id);
        return (
          <Fold open={shown.has(row.id)}>
            <div
              className="flex min-w-0 items-center gap-1.5"
              style={{ paddingLeft: row.depth * 26 }}
            >
              {row.children > 0 && !searching ? (
                <button
                  type="button"
                  aria-expanded={open}
                  aria-label={t(open ? "collapse" : "expand", { name })}
                  onClick={(event) => {
                    event.stopPropagation();
                    toggle(row.id);
                  }}
                  onKeyDown={(event) => event.stopPropagation()}
                  className="flex h-6 w-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-muted hover:text-foreground"
                >
                  <ChevronRight
                    className={cn(
                      "h-4 w-4 transition-transform",
                      open && "rotate-90"
                    )}
                  />
                </button>
              ) : (
                <span className="w-6 shrink-0" />
              )}
              <EntityAvatar
                size={row.depth ? 22 : 26}
                hue={deterministicHue(row.id)}
                icon={<ProjectIcon strokeWidth={1.85} />}
                aria-hidden
              />
              <div className="ml-1 min-w-0">
                <div className="truncate text-compact font-medium">
                  {name}
                  {!open && (
                    <span className="ml-2 font-normal text-muted-foreground">
                      {t("subfolders", { count: row.children })}
                    </span>
                  )}
                </div>
                {row.description && (
                  <div className="max-w-xl truncate text-caption text-muted-foreground">
                    {row.description}
                  </div>
                )}
              </div>
            </div>
          </Fold>
        );
      },
    },
    {
      header: t("columns.activity"),
      accessor: "activity",
      headerClassName: "w-[180px]",
      render: (activity: string | null, row: FolderTreeRow) => (
        <Fold open={shown.has(row.id)}>
          <span className="text-caption text-muted-foreground">
            {activity ?? "—"}
          </span>
        </Fold>
      ),
    },
  ];

  return (
    <Table
      data={rows}
      columns={columns}
      rowProps={(row: FolderTreeRow) =>
        shown.has(row.id)
          ? {
              className:
                "[&>td]:transition-[padding] [&>td]:duration-200 motion-reduce:[&>td]:transition-none",
            }
          : {
              inert: true,
              "aria-hidden": true,
              className:
                "border-transparent [&>td]:!py-0 [&>td]:transition-[padding] [&>td]:duration-200 motion-reduce:[&>td]:transition-none",
            }
      }
      rowHref={(row: FolderTreeRow) => `/projects/${row.id}`}
    />
  );
}
