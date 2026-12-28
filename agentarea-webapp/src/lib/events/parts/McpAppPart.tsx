"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { useTranslations } from "next-intl";
import { ArrowLeft, ChevronDown } from "lucide-react";
import {
  openMcpAppLinkAction,
  type OpenedMcpApp,
} from "@/app/w/[workspace]/(main)/apps/actions";
import { HtmlPreview } from "@/components/files/html-preview";
import McpAppFrame from "@/components/McpAppFrame/McpAppFrame";
import { Button } from "@/components/ui/button";
import type { McpAppLink } from "@/lib/apps/links";
import {
  chatMcpApp,
  type ChatMcpApp,
  type ChatMcpAppResource,
} from "@/lib/apps/mcp/chat";
import { EntityIcon } from "@/lib/entity-icons";
import { cn } from "@/lib/utils";
import { currentWorkspaceHeaders } from "@/lib/workspace-browser";
import type { Part } from "../contract";

type View =
  | { phase: "loading" }
  | { phase: "ready"; app: ChatMcpAppResource }
  | { phase: "failed"; error: string };

async function readAppResource(app: ChatMcpApp): Promise<View> {
  try {
    const response = await fetch(
      `/api/mcp-apps/${encodeURIComponent(app.instanceId)}/${encodeURIComponent(app.toolName)}`,
      { headers: currentWorkspaceHeaders(), cache: "no-store" }
    );
    if (response.ok) {
      return {
        phase: "ready",
        app: (await response.json()) as ChatMcpAppResource,
      };
    }
    const body = (await response.json().catch(() => null)) as {
      detail?: string;
    } | null;
    return {
      phase: "failed",
      error: body?.detail ?? `HTTP ${response.status}`,
    };
  } catch (error) {
    return {
      phase: "failed",
      error: error instanceof Error ? error.message : String(error),
    };
  }
}

type Linked =
  | { state: "opening"; toolName: string }
  | { state: "open"; app: OpenedMcpApp; key: number }
  | { state: "failed"; toolName: string; error: string };

/** "show_task" → "Show task": a name for the app before its title is read. */
function humanize(name: string): string {
  const words = name.replace(/[_-]+/g, " ").trim();
  return words ? words.charAt(0).toUpperCase() + words.slice(1) : name;
}

/** The call's plain arguments, "AAD-2" for `{ key: "AAD-2" }`: what tells one app row from the next. */
function argumentSummary(args: Record<string, unknown>): string {
  const text = Object.values(args)
    .filter(
      (value) =>
        (typeof value === "string" && value.trim()) ||
        typeof value === "number" ||
        typeof value === "boolean"
    )
    .map(String)
    .join(" · ");
  return text.length > 80 ? `${text.slice(0, 79)}…` : text;
}

function ChatMcpAppView({ app, folded }: { app: ChatMcpApp; folded: boolean }) {
  const t = useTranslations("AppsPage");
  const [view, setView] = useState<View>({ phase: "loading" });
  const [userOpen, setUserOpen] = useState<boolean | null>(null);
  const open = userOpen ?? !folded;
  // Another UI of the connection the app linked to; it takes the app's place
  // until the user goes back.
  const [linked, setLinked] = useState<Linked | null>(null);

  useEffect(() => {
    let current = true;
    void readAppResource(app).then((next) => {
      if (current) setView(next);
    });
    return () => {
      current = false;
    };
  }, [app]);

  const openLink = useCallback(
    async (link: McpAppLink) => {
      setUserOpen(true);
      setLinked({ state: "opening", toolName: link.toolName });
      const opened = await openMcpAppLinkAction(
        app.instanceId,
        link.toolName,
        link.params
      ).catch((error: unknown) => ({
        ok: false as const,
        error: error instanceof Error ? error.message : String(error),
      }));
      setLinked(
        opened.ok
          ? { state: "open", app: opened.app, key: Date.now() }
          : { state: "failed", toolName: link.toolName, error: opened.error }
      );
    },
    [app.instanceId]
  );

  const title =
    linked?.state === "open"
      ? linked.app.title
      : linked
        ? humanize(linked.toolName)
        : view.phase === "ready"
          ? view.app.title
          : humanize(app.toolName);
  const detail = linked ? "" : argumentSummary(app.arguments);

  return (
    <div className="flex min-w-0 flex-col">
      <div className="flex min-w-0 items-center gap-1">
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setUserOpen(!open)}
          className="flex min-w-0 items-center gap-1.5 rounded-md px-2 py-1 text-compact text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
        >
          <EntityIcon kind="app" className="h-3.5 w-3.5 shrink-0" />
          <span className="truncate">{title}</span>
          {detail && (
            <span className="truncate font-mono text-caption">{detail}</span>
          )}
          <ChevronDown
            aria-hidden
            className={cn(
              "h-3.5 w-3.5 shrink-0 transition-transform motion-reduce:transition-none",
              !open && "-rotate-90"
            )}
          />
        </button>
        {linked && open && (
          <Button
            variant="ghost"
            size="xs"
            className="text-muted-foreground"
            onClick={() => setLinked(null)}
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            {t("back")}
          </Button>
        )}
      </div>
      {open && linked?.state === "opening" && (
        <div className="flex h-24 items-center justify-center rounded-xl border border-border text-body text-muted-foreground">
          {t("loading")}
        </div>
      )}
      {open && linked?.state === "failed" && (
        <div
          role="alert"
          className="rounded-xl border border-border p-3 text-body text-destructive"
        >
          <p className="font-medium">{t("openAppError")}</p>
          <p className="mt-1 break-words text-muted-foreground">
            {linked.error}
          </p>
        </div>
      )}
      {open && linked?.state === "open" && (
        <McpAppFrame
          key={linked.key}
          instanceId={app.instanceId}
          toolName={linked.app.toolName}
          title={linked.app.title}
          resource={linked.app.resource}
          entryArguments={linked.app.arguments}
          displayMode="inline"
          onOpenApp={openLink}
        />
      )}
      {open && !linked && view.phase === "loading" && (
        <div className="flex h-24 items-center justify-center rounded-xl border border-border text-body text-muted-foreground">
          {t("loading")}
        </div>
      )}
      {open && !linked && view.phase === "failed" && (
        <div
          role="alert"
          className="rounded-xl border border-border p-3 text-body text-status-danger"
        >
          <p className="font-medium">{t("resourceError")}</p>
          <p className="mt-1 break-words text-muted-foreground">{view.error}</p>
        </div>
      )}
      {open && !linked && view.phase === "ready" && view.app.pageVersion && (
        <div className="h-[480px] overflow-hidden rounded-xl border border-border">
          <HtmlPreview
            html={view.app.resource.html}
            title={view.app.title}
            app={{ id: app.instanceId, version: view.app.pageVersion }}
          />
        </div>
      )}
      {open && !linked && view.phase === "ready" && !view.app.pageVersion && (
        <McpAppFrame
          instanceId={app.instanceId}
          toolName={app.toolName}
          title={view.app.title}
          resource={view.app.resource}
          entryArguments={app.arguments}
          toolResult={app.result}
          displayMode="inline"
          onOpenApp={openLink}
        />
      )}
    </div>
  );
}

/**
 * The MCP App a tool result opens, shown over the agent's own call. The part
 * is rebuilt on every stream update, so the app is keyed by its content: the
 * frame restarts only when the call it shows changes.
 */
export const McpAppPart: React.FC<{ part: Part; folded?: boolean }> = ({
  part,
  folded = false,
}) => {
  const app = chatMcpApp(part);
  const identity = app ? JSON.stringify(app) : null;
  const stable = useMemo(
    () => (identity ? (JSON.parse(identity) as ChatMcpApp) : null),
    [identity]
  );
  return stable ? <ChatMcpAppView app={stable} folded={folded} /> : null;
};

export default McpAppPart;
