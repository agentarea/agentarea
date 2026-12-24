"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetTrigger } from "@/components/ui/sheet";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { ENTITY_ICONS } from "@/lib/entity-icons";
import { skillDisplay } from "@/lib/skill-display";
import { TaskResourcePanel } from "./TaskResourcePanel";

const ConnectionIcon = ENTITY_ICONS.mcp;
const SkillIcon = ENTITY_ICONS.skill;

export type TaskResourceRef = {
  id: string;
  name?: string | null;
  /**
   * Display-only, resolved the same way the connections list resolves it.
   * Stripped before the task is submitted — the runtime looks a resource up by
   * id, and a logo URL has no business in the run's parameters.
   */
  iconUrl?: string | null;
  /** The tools or operations the task may call; null for all of them. */
  allowedTools?: string[] | null;
};

type TaskResourceAttachProps = {
  connections: TaskResourceRef[];
  skills: TaskResourceRef[];
  onConnectionsChange: (next: TaskResourceRef[]) => void;
  onSkillsChange: (next: TaskResourceRef[]) => void;
  disabled?: boolean;
  /** Opened from outside, e.g. the composer's add menu; uncontrolled when absent. */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
};

/**
 * Attach connections (MCP servers and API connections) and skills to a single
 * run, on top of whatever the agent already carries.
 *
 * The agent owns its capabilities; this is the one-off addition for a task
 * being written right now. A connection may be narrowed to some of its tools
 * for the task, as it may be for an agent.
 */
export function TaskResourceAttach({
  connections,
  skills,
  onConnectionsChange,
  onSkillsChange,
  disabled,
  open: openProp,
  onOpenChange,
}: TaskResourceAttachProps) {
  const t = useTranslations("Pickers");
  const [openState, setOpenState] = useState(false);
  const open = openProp ?? openState;
  const setOpen = (next: boolean) => {
    setOpenState(next);
    onOpenChange?.(next);
  };
  const names = [
    ...connections.map((ref) => ref.name ?? ref.id),
    // Read the way the panel lists them, not as the raw imported slug.
    ...skills.map((ref) => skillDisplay({ name: ref.name ?? ref.id }).title),
  ];

  // A count per kind rather than a chip per resource: the chips wrapped the
  // composer's bottom row and crushed the agent and policy pickers beside them.
  // Which ones are attached is a hover away, and the sheet is where they change.
  const counts = [
    { kind: "connection", Icon: ConnectionIcon, count: connections.length },
    { kind: "skill", Icon: SkillIcon, count: skills.length },
  ].filter((entry) => entry.count > 0);

  return (
    <TooltipProvider delayDuration={300}>
      <Sheet modal={false} open={open} onOpenChange={setOpen}>
        <Tooltip>
          <SheetTrigger asChild>
            <TooltipTrigger asChild>
              {/* Sized and coloured like the agent/policy pickers beside it,
                  with the attach button's grey hover. */}
              <Button
                type="button"
                variant="ghost"
                size="xs"
                disabled={disabled}
                aria-label={
                  names.length
                    ? `${t("attachTitle")}: ${names.join(", ")}`
                    : t("attachTitle")
                }
                className="h-7 min-w-7 shrink-0 gap-2 rounded-md px-1.5 text-compact text-muted-foreground hover:bg-muted hover:text-muted-foreground data-[state=open]:bg-muted data-[state=open]:text-muted-foreground dark:hover:bg-muted"
              >
                {counts.length ? (
                  counts.map(({ kind, Icon, count }) => (
                    <span key={kind} className="flex items-center gap-1">
                      <Icon />
                      {/* Icon and number take the pickers' two greys. */}
                      <span className="tabular-nums dark:text-foreground">
                        {count}
                      </span>
                    </span>
                  ))
                ) : (
                  <Plus />
                )}
              </Button>
            </TooltipTrigger>
          </SheetTrigger>
          <TooltipContent side="top" className="max-w-64">
            {names.length ? (
              <ul className="space-y-0.5">
                {names.map((name, index) => (
                  <li key={index} className="truncate">
                    {name}
                  </li>
                ))}
              </ul>
            ) : (
              t("attachTitle")
            )}
          </TooltipContent>
        </Tooltip>

        <SheetContent
          side="right"
          hideOverlay
          className="flex flex-col gap-0 overflow-hidden p-0 sm:w-[420px] sm:max-w-[420px]"
        >
          <TaskResourcePanel
            connections={connections}
            skills={skills}
            onConnectionsChange={onConnectionsChange}
            onSkillsChange={onSkillsChange}
          />
        </SheetContent>
      </Sheet>
    </TooltipProvider>
  );
}
