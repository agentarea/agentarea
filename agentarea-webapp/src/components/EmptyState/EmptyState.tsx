"use client";

import type { ReactNode } from "react";
import { motion } from "framer-motion";
import {
  Ban,
  Blocks,
  Bot,
  BotOff,
  Brain,
  CheckCircle2,
  ChevronsLeftRightEllipsis,
  Clock,
  Cpu,
  DollarSign,
  Key,
  Link,
  List,
  Network,
  Receipt,
  ScrollText,
  Server,
  Shield,
  Sparkles,
  Timer,
  Unplug,
  Wallet,
  Zap,
  type LucideIcon,
} from "lucide-react";
import ErrorScene from "@/components/illustrations/ErrorScene";
import NoMatchesScene from "@/components/illustrations/NoMatchesScene";
import {
  EmptyState as EmptyStateComponent,
  type EmptyStateHint,
  type EmptyStateVisualSize,
} from "@/components/ui/empty-state";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { cn } from "@/lib/utils";

type EmptyStateProps = {
  title: string;
  description?: string;
  /** What you can do from here — one line per concrete route forward. */
  hints?: EmptyStateHint[];
  icons?: LucideIcon[];
  /** A picture of what the page holds once filled, in place of the icons. */
  visual?: ReactNode;
  /** How wide `visual` may grow: page ("lg"), tab ("md") or panel ("sm"). */
  visualSize?: EmptyStateVisualSize;
  /**
   * A state every screen shares, with its own picture drawn small: "noMatches"
   * when a search or filter found nothing, "error" when a load failed. Title,
   * description and actions stay the caller's, since what failed or what was
   * searched differs.
   */
  variant?: "noMatches" | "error";
  iconsType?:
    | "404"
    | "agent"
    | "apiKey"
    | "audit"
    | "healthy"
    | "llm"
    | "mcp"
    | "payments"
    | "skills"
    | "tasks"
    | "triggers";
  action?: {
    label: string;
    href?: string;
    onClick?: () => void;
  };
  additionAction?: {
    label: string;
    href?: string;
    onClick?: () => void;
  };
  /** Extra classes merged onto the card — e.g. to make it borderless/compact. */
  className?: string;
  /** Tint applied to the emphasized (center / single) icon. */
  accentClassName?: string;
};

export default function EmptyState({
  description,
  hints,
  title,
  action,
  additionAction,
  icons,
  visual,
  visualSize,
  variant,
  iconsType,
  className,
  accentClassName,
}: EmptyStateProps) {
  const router = useWorkspaceRouter();
  const resolvedIcons =
    icons ||
    (iconsType
      ? iconsType === "404"
        ? [Ban, Unplug, BotOff]
        : iconsType === "agent"
          ? [Zap, Bot, Shield]
          : iconsType === "apiKey"
            ? [Key, Shield, Zap]
            : iconsType === "llm"
              ? [Sparkles, Cpu, Brain]
              : iconsType === "mcp"
                ? [Server, Network, Link]
                : iconsType === "payments"
                  ? [DollarSign, Wallet, Receipt]
                  : iconsType === "tasks"
                    ? [List, Bot, Blocks]
                    : iconsType === "triggers"
                      ? [Zap, Clock, Timer]
                      : iconsType === "audit"
                        ? [ScrollText, Shield, Clock]
                        : iconsType === "healthy"
                          ? [Shield, CheckCircle2, Sparkles]
                          : iconsType === "skills"
                            ? [Sparkles, Zap, Blocks]
                            : [Bot, Blocks, ChevronsLeftRightEllipsis]
      : [Bot, Blocks, ChevronsLeftRightEllipsis]);

  return (
    <motion.div
      className="flex w-full items-center justify-center"
      initial={{ opacity: 0, y: 10 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.5 }}
    >
      <EmptyStateComponent
        className={cn("max-w-auto w-full", className)}
        title={title}
        description={description || ""}
        hints={hints}
        icons={resolvedIcons}
        visual={
          variant === "noMatches" ? (
            <NoMatchesScene />
          ) : variant === "error" ? (
            <ErrorScene />
          ) : (
            visual
          )
        }
        visualSize={variant ? (visualSize ?? "sm") : visualSize}
        accentClassName={accentClassName}
        action={
          action
            ? {
                label: action.label,
                onClick: () =>
                  action.onClick
                    ? action.onClick()
                    : action.href
                      ? router.push(action.href)
                      : undefined,
              }
            : undefined
        }
        additionAction={
          additionAction
            ? {
                label: additionAction.label,
                onClick: () =>
                  additionAction.onClick
                    ? additionAction.onClick()
                    : additionAction.href
                      ? router.push(additionAction.href)
                      : undefined,
              }
            : undefined
        }
      />
    </motion.div>
  );
}
