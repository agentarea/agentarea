"use client";

import { useEffect, useRef, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import * as TabsPrimitive from "@radix-ui/react-tabs";
import { Plus, X } from "lucide-react";
import { FileTypeIcon } from "@/components/Chat/utils/fileIcon";
import { cn } from "@/lib/utils";

/** The strip above the browser's content: each open file.
 *
 * Must be rendered inside a Radix `Tabs` whose value is the folder sentinel or
 * an open file's path. The folder has no tab of its own: the tree beside it
 * already names it, and closing the last file goes back to it. */
export function FileTabStrip({
  open,
  active,
  onClose,
  onNew,
  newLabel,
  describe,
}: {
  open: string[];
  /** The focused file, or null while the folder tab is showing. */
  active: string | null;
  onClose: (path: string) => void;
  /** A new file, made from the end of the strip. */
  onNew?: () => void;
  newLabel?: string;
  /** What a tab shows when it is not a file named by its path. */
  describe?: (id: string) => { name: string; icon: ReactNode; title: string };
}) {
  const t = useTranslations("FilesPage");
  const activeRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    activeRef.current?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }, [active]);
  return (
    <TabsPrimitive.List
      aria-label={t("openFiles")}
      className="flex h-10 min-w-0 flex-1 items-center gap-1 overflow-x-auto px-2"
    >
      {open.map((path) => {
        const base = path.split("/").pop() || path;
        const { name, icon, title } = describe?.(path) ?? {
          name: base,
          icon: <FileTypeIcon name={base} className="h-3.5 w-3.5" />,
          title: path,
        };
        const isActive = path === active;
        return (
          <div
            key={path}
            ref={isActive ? activeRef : undefined}
            className={cn(
              "group flex h-7 shrink-0 items-center gap-1.5 rounded-md pl-2.5 pr-1 text-body",
              isActive ? "bg-muted" : "hover:bg-muted/60"
            )}
          >
            <TabsPrimitive.Trigger
              value={path}
              className={cn(
                "flex items-center gap-1.5 outline-none",
                isActive ? "text-foreground" : "text-muted-foreground"
              )}
            >
              {icon}
              <span className="max-w-[180px] truncate" title={title}>
                {name}
              </span>
            </TabsPrimitive.Trigger>
            <button
              type="button"
              onClick={(event) => {
                event.stopPropagation();
                onClose(path);
              }}
              className={cn(
                "rounded p-0.5 text-muted-foreground hover:bg-background hover:text-foreground",
                isActive ? "opacity-70" : "opacity-0 group-hover:opacity-70"
              )}
              aria-label={t("closeTab", { name })}
            >
              <X className="h-3 w-3" />
            </button>
          </div>
        );
      })}
      {onNew && (
        <button
          type="button"
          onClick={onNew}
          className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground"
          aria-label={newLabel}
          title={newLabel}
        >
          <Plus className="h-4 w-4" />
        </button>
      )}
    </TabsPrimitive.List>
  );
}
