"use client";

import { createElement, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import Image from "next/image";
import { Globe, Plug, Wrench, type LucideIcon } from "lucide-react";
import { getBuiltinToolIcon } from "@/app/w/[workspace]/(main)/agents/create/utils/builtinToolUtils";
import { AgentAreaMark } from "@/components/AgentAreaMark";
import { Hint } from "@/components/ui/hint";
import { ENTITY_ICONS } from "@/lib/entity-icons";
import { cn } from "@/lib/utils";
import { AgentToolIcon } from "@/utils/agentToolIcons";
import { splitAgentTools } from "./inbound";

type AgentToolIconsProps = {
  tools: AgentToolIcon[];
  maxDisplay?: number;
  className?: string;
};

const CIRCLE =
  "flex h-6 w-6 items-center justify-center overflow-hidden rounded-full border border-zinc-200 bg-white dark:border-zinc-800 dark:bg-zinc-900";

const INITIALS_MARK =
  "grid h-full w-full place-items-center bg-zinc-900 text-[8px] font-semibold leading-none text-white dark:bg-zinc-100 dark:text-zinc-950";

/** A ref that resolved to nothing — the runtime skips it, so say so. */
function isUnresolved(tool: AgentToolIcon): boolean {
  return "resolved" in tool && !tool.resolved;
}

function toolTitle(tool: AgentToolIcon): string {
  return isUnresolved(tool) ? `${tool.label} (not connected)` : tool.label;
}

function ToolChip({ tool }: { tool: AgentToolIcon }) {
  return <Hint label={toolTitle(tool)}>{chipBody(tool)}</Hint>;
}

/** The AgentArea "A" in a small dark disc, pinned to a glyph's corner. */
function PlatformBadge() {
  return (
    <span className="absolute -bottom-0.5 -right-0.5 grid h-3 w-3 place-items-center rounded-full bg-zinc-900 ring-[1.5px] ring-white dark:bg-zinc-100 dark:ring-zinc-900">
      <AgentAreaMark className="h-[6px] w-[6px] text-white dark:text-zinc-900" />
    </span>
  );
}

/** A platform tool: its glyph in the usual circle, marked as AgentArea's own. */
function PlatformChip({ icon }: { icon: LucideIcon }) {
  return (
    <span className="relative inline-flex shrink-0">
      <span className={CIRCLE}>
        {createElement(icon, {
          className: "h-3.5 w-3.5 text-muted-foreground",
        })}
      </span>
      <PlatformBadge />
    </span>
  );
}

function chipBody(tool: AgentToolIcon) {
  if (tool.kind === "builtin") {
    return <PlatformChip icon={getBuiltinToolIcon(tool.toolName)} />;
  }

  if (tool.kind === "mcp" && tool.src) {
    return (
      <div className={CIRCLE}>
        <Image
          src={tool.src}
          alt={tool.label}
          width={24}
          height={24}
          className="h-full w-full object-contain"
        />
      </div>
    );
  }

  // OpenAPI connections carry no logo, so the domain initials are their mark —
  // the same identity the /connections page shows.
  if (tool.kind === "openapi" && tool.initials) {
    return (
      <div className={CIRCLE}>
        <span className={INITIALS_MARK}>{tool.initials}</span>
      </div>
    );
  }

  const unresolved = isUnresolved(tool);
  return (
    <div className={cn(CIRCLE, unresolved && "border-dashed opacity-40")}>
      {createElement(fallbackIcon(tool), {
        className: "h-3.5 w-3.5 text-muted-foreground",
      })}
    </div>
  );
}

function fallbackIcon(tool: AgentToolIcon) {
  if (tool.kind === "openapi") return Globe;
  if (tool.kind === "agent") return ENTITY_ICONS.agent;
  return Plug;
}

// Just the glyph (no circle), for inline icon+label chips.
function ToolGlyph({ tool }: { tool: AgentToolIcon }) {
  if (tool.kind === "builtin") {
    const icon = getBuiltinToolIcon(tool.toolName);
    return createElement(icon, {
      className: "h-3.5 w-3.5 shrink-0 text-muted-foreground",
    });
  }
  if (tool.kind === "mcp" && tool.src) {
    return (
      <Image
        src={tool.src}
        alt={tool.label}
        width={14}
        height={14}
        className="h-3.5 w-3.5 shrink-0 rounded-sm object-contain"
      />
    );
  }
  if (tool.kind === "openapi" && tool.initials) {
    return (
      <span
        className={cn(
          INITIALS_MARK,
          "h-3.5 w-3.5 shrink-0 rounded-sm text-[7px]"
        )}
      >
        {tool.initials}
      </span>
    );
  }
  return createElement(fallbackIcon(tool), {
    className: cn(
      "h-3.5 w-3.5 shrink-0 text-muted-foreground",
      isUnresolved(tool) && "opacity-40"
    ),
  });
}

/** A tool's mark sized for the dark tooltip. */
function HintGlyph({ tool }: { tool: AgentToolIcon }) {
  if (tool.kind === "mcp" && tool.src) {
    return (
      <span className="grid h-4 w-4 shrink-0 place-items-center overflow-hidden rounded-sm bg-white">
        <Image
          src={tool.src}
          alt=""
          width={16}
          height={16}
          className="h-full w-full object-contain"
        />
      </span>
    );
  }
  if (tool.kind === "openapi" && tool.initials) {
    return (
      <span className="grid h-4 w-4 shrink-0 place-items-center rounded-sm bg-white text-[7px] font-semibold leading-none text-zinc-900">
        {tool.initials}
      </span>
    );
  }
  const icon =
    tool.kind === "builtin"
      ? getBuiltinToolIcon(tool.toolName)
      : fallbackIcon(tool);
  return createElement(icon, {
    "aria-hidden": true,
    className: "h-4 w-4 shrink-0 text-white/60",
  });
}

/** A titled list of tools, one per line with its mark, for a tooltip. */
function ToolListHint({
  title,
  mark,
  tools,
}: {
  title: string;
  mark?: ReactNode;
  tools: AgentToolIcon[];
}) {
  return (
    <span className="flex min-w-[160px] flex-col gap-1.5 py-1">
      <span className="flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-wide text-white/50">
        {mark}
        {title}
      </span>
      {tools.map((tool, index) => (
        <span
          key={index}
          className={cn(
            "flex items-center gap-2 whitespace-nowrap",
            isUnresolved(tool) && "opacity-50"
          )}
        >
          <HintGlyph tool={tool} />
          {toolTitle(tool)}
        </span>
      ))}
    </span>
  );
}

/** Icon + label chips — for detail views where tool names should be visible. */
export function AgentToolPills({
  tools,
  className,
}: {
  tools: AgentToolIcon[];
  className?: string;
}) {
  if (!tools.length) return null;
  return (
    <div className={cn("flex flex-wrap gap-1.5", className)}>
      {tools.map((tool, index) => (
        <Hint key={index} label={toolTitle(tool)}>
          <span
            className={cn(
              "inline-flex min-w-0 items-center gap-1.5 rounded-full border border-border bg-muted/40 px-2 py-0.5 text-[11.5px] text-foreground/80",
              isUnresolved(tool) && "border-dashed opacity-60"
            )}
          >
            <ToolGlyph tool={tool} />
            <span className="max-w-[150px] truncate">{tool.label}</span>
          </span>
        </Hint>
      ))}
    </div>
  );
}

export function AgentToolIcons({
  tools,
  maxDisplay = 5,
  className,
}: AgentToolIconsProps) {
  const t = useTranslations("AgentsPage");
  const moreTitle = t("moreConnections");
  if (!tools.length) return null;

  const shown = tools.slice(0, maxDisplay);
  const extra = tools.length - shown.length;

  return (
    <div
      className={cn("z-10 flex -space-x-1.5 rtl:space-x-reverse", className)}
    >
      {shown.map((tool, index) => (
        <ToolChip key={index} tool={tool} />
      ))}
      {extra > 0 && (
        <Hint
          label={
            <ToolListHint title={moreTitle} tools={tools.slice(maxDisplay)} />
          }
        >
          <div className="flex h-6 w-6 items-center justify-center rounded-full border border-zinc-200 bg-white text-center text-xs font-light text-zinc-400 dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-200">
            +{extra}
          </div>
        </Hint>
      )}
    </div>
  );
}

/**
 * What the agent is connected to: the outside apps as logos, then the
 * platform's own tools (files, shell, web) as one AgentArea-marked chip with a
 * count, named on hover. Mixing the two in one stack made neither readable.
 */
export function AgentConnections({
  tools,
  maxDisplay = 3,
}: {
  tools: AgentToolIcon[];
  maxDisplay?: number;
}) {
  const t = useTranslations("AgentsPage");
  const { connections, builtin } = splitAgentTools(tools);

  if (connections.length === 0 && builtin.length === 0) {
    return <span className="text-xs text-muted-foreground">—</span>;
  }

  return (
    <div className="flex min-w-0 items-center gap-2.5">
      {connections.length > 0 && (
        <AgentToolIcons maxDisplay={maxDisplay} tools={connections} />
      )}
      {builtin.length > 0 && (
        <Hint
          label={
            <ToolListHint
              title={t("platformTools")}
              mark={<AgentAreaMark className="h-2.5 w-2.5 text-white/70" />}
              tools={builtin}
            />
          }
        >
          <span
            aria-label={`${t("platformTools")}: ${builtin.map((tool) => tool.label).join(", ")}`}
            className="inline-flex shrink-0 items-center gap-1"
          >
            <PlatformChip icon={Wrench} />
            <span className="text-xs tabular-nums text-muted-foreground">
              {builtin.length}
            </span>
          </span>
        </Hint>
      )}
    </div>
  );
}
