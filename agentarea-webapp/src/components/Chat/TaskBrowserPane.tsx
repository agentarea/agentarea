"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { ArrowLeft, ArrowRight, Globe, RotateCw, X } from "lucide-react";
import FormError from "@/components/FormError";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { formatApiError } from "@/lib/api-errors";
import {
  keyAction,
  takeAction,
  type BrowserAction,
  type BrowserFrame,
} from "@/lib/task-browser";
import { cn } from "@/lib/utils";
import { currentWorkspaceHeaders } from "@/lib/workspace-browser";

/** How long the pane waits before it looks again: at an open page, and at none. */
const OPEN_EVERY_MS = 1_000;
const CLOSED_EVERY_MS = 4_000;

/**
 * The browser the agent uses in this task, live beside the conversation. The
 * person sees its page and can click, type and open addresses in it.
 */
export function TaskBrowserPane({
  taskId,
  instanceId,
  onClose,
}: {
  taskId: string;
  instanceId: string;
  onClose: () => void;
}) {
  const t = useTranslations("TaskBrowser");
  const [frame, setFrame] = useState<BrowserFrame | null>(null);
  const [error, setError] = useState<string | null>(null);
  // What the person is typing into the address bar; null follows the page.
  const [address, setAddress] = useState<string | null>(null);
  const queue = useRef<BrowserAction[]>([]);
  const wake = useRef<() => void>(() => {});

  const act = useCallback((action: BrowserAction) => {
    queue.current.push(action);
    wake.current();
  }, []);

  // One request at a time: what the person did, or a look at the page.
  useEffect(() => {
    const stop = new AbortController();
    const nap = (ms: number) =>
      new Promise<void>((resolve) => {
        const timer = setTimeout(resolve, ms);
        wake.current = () => {
          clearTimeout(timer);
          resolve();
        };
      });
    const follow = async () => {
      let every = OPEN_EVERY_MS;
      while (!stop.signal.aborted) {
        const action = takeAction(queue.current);
        if (action || !document.hidden) {
          try {
            const response = await fetch(
              `/api/tasks/${taskId}/browser/${instanceId}`,
              {
                method: "POST",
                headers: {
                  "Content-Type": "application/json",
                  ...currentWorkspaceHeaders(),
                },
                body: JSON.stringify({ action }),
                signal: stop.signal,
              }
            );
            const body = await response.json();
            if (!response.ok) throw body;
            const next = body as BrowserFrame;
            setFrame(next);
            setError(next.error ?? null);
            every = next.open ? OPEN_EVERY_MS : CLOSED_EVERY_MS;
          } catch (err) {
            if (stop.signal.aborted) return;
            console.error("Task browser:", err);
            setError(formatApiError(err));
            every = CLOSED_EVERY_MS;
          }
        }
        if (queue.current.length === 0) await nap(every);
      }
    };
    void follow();
    return () => {
      stop.abort();
      wake.current();
    };
  }, [taskId, instanceId]);

  /** Where on the page the pointer is: the picture is scaled to the pane. */
  const pointOf = (event: React.MouseEvent<HTMLImageElement>) => {
    const image = event.currentTarget;
    const box = image.getBoundingClientRect();
    return {
      x: ((event.clientX - box.left) / box.width) * image.naturalWidth,
      y: ((event.clientY - box.top) / box.height) * image.naturalHeight,
    };
  };

  const open = frame?.open === true;
  const pages = frame?.pages ?? [];

  return (
    <aside
      aria-label={t("title")}
      className="flex h-full w-[min(960px,55vw)] shrink-0 flex-col border-l bg-background max-md:fixed max-md:inset-0 max-md:z-40 max-md:w-full"
    >
      <div className="flex h-9 shrink-0 items-center gap-1 border-b pl-3 pr-1.5">
        <div className="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto">
          {pages.length === 0 ? (
            <span className="flex items-center gap-1.5 text-xs font-medium">
              <Globe className="h-3.5 w-3.5" />
              {t("title")}
            </span>
          ) : (
            pages.map((page) => (
              <Button
                key={page.pageId}
                size="xs"
                variant="ghost"
                aria-pressed={page.isActive}
                title={page.url}
                className={cn("max-w-48", page.isActive && "bg-muted")}
                onClick={() => act({ type: "select", pageId: page.pageId })}
              >
                <Globe />
                <span className="truncate">{page.title || page.url}</span>
              </Button>
            ))
          )}
        </div>
        <Button
          size="icon"
          variant="ghost"
          className="h-6 w-6 text-muted-foreground"
          aria-label={t("close")}
          onClick={onClose}
        >
          <X className="h-3.5 w-3.5" />
        </Button>
      </div>

      <form
        className="flex shrink-0 items-center gap-1 border-b px-1.5 py-1"
        onSubmit={(event) => {
          event.preventDefault();
          if (address?.trim()) act({ type: "open", url: address.trim() });
          setAddress(null);
        }}
      >
        {(
          [
            ["back", ArrowLeft],
            ["forward", ArrowRight],
            ["reload", RotateCw],
          ] as const
        ).map(([type, Icon]) => (
          <Button
            key={type}
            type="button"
            size="icon"
            variant="ghost"
            className="h-7 w-7"
            aria-label={t(type)}
            disabled={!open}
            onClick={() => act({ type })}
          >
            <Icon className="h-3.5 w-3.5" />
          </Button>
        ))}
        <Input
          className="h-7 text-xs"
          aria-label={t("address")}
          placeholder={t("address")}
          disabled={!open}
          value={address ?? frame?.url ?? ""}
          onChange={(event) => setAddress(event.target.value)}
          onFocus={(event) => event.target.select()}
          onBlur={() => setAddress(null)}
        />
      </form>

      {error && <FormError className="m-2">{error}</FormError>}

      {open && frame.image ? (
        <div
          role="application"
          aria-label={t("page")}
          tabIndex={0}
          className="min-h-0 flex-1 overflow-auto bg-muted outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
          onKeyDown={(event) => {
            const action = keyAction(event);
            if (!action) return;
            event.preventDefault();
            act(action);
          }}
          onPaste={(event) => {
            event.preventDefault();
            const text = event.clipboardData.getData("text/plain");
            if (text) act({ type: "text", text });
          }}
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={frame.image}
            alt={t("page")}
            draggable={false}
            className="block h-auto w-full select-none"
            onClick={(event) => act({ type: "click", ...pointOf(event) })}
            onWheel={(event) =>
              act({ type: "scroll", ...pointOf(event), dy: event.deltaY })
            }
          />
        </div>
      ) : (
        <p className="m-auto max-w-xs px-4 text-center text-sm text-muted-foreground">
          {frame ? t("closed") : t("opening")}
        </p>
      )}
    </aside>
  );
}
