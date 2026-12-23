"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import {
  ArrowLeft,
  ArrowRight,
  Globe,
  KeyRound,
  RotateCw,
  X,
} from "lucide-react";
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
import { viewBrowser } from "@/lib/task-browser-client";
import { cn } from "@/lib/utils";

/** How long the pane waits before it looks again: at an open page, and at none. */
const OPEN_EVERY_MS = 1_000;
const CLOSED_EVERY_MS = 4_000;
/**
 * How long it goes on looking once nobody uses the browser. Each look keeps
 * the server running, and the memory it takes on its machine.
 */
const UNUSED_AFTER_MS = 5 * 60_000;

/**
 * A browser of this task, live beside the conversation. The
 * person sees its page and can click, type and open addresses in it.
 */
export function TaskBrowserPane({
  taskId,
  instanceId,
  keepsLogin,
  request,
  onRequestTaken,
  agentWorks,
}: {
  taskId: string;
  instanceId: string;
  /** Offer to keep the logins made here for the connection's later tasks. */
  keepsLogin: boolean;
  /** An address to open in a page of its own, from a link in the conversation. */
  request: string | null;
  onRequestTaken: () => void;
  agentWorks: boolean;
}) {
  const t = useTranslations("TaskBrowser");
  const [frame, setFrame] = useState<BrowserFrame | null>(null);
  const [error, setError] = useState<string | null>(null);
  // Of the person's last action: it stays until their next one.
  const [actionError, setActionError] = useState<string | null>(null);
  // What the person is typing into the address bar; null follows the page.
  const [address, setAddress] = useState<string | null>(null);
  // The action under way that takes long enough to say so.
  const [busy, setBusy] = useState<"new" | "keep" | null>(null);
  const [kept, setKept] = useState(false);
  const queue = useRef<BrowserAction[]>([]);
  const wake = useRef<() => void>(() => {});

  const usedAt = useRef(0);
  const works = useRef(agentWorks);
  useEffect(() => {
    works.current = agentWorks;
    usedAt.current = Date.now();
  }, [agentWorks]);

  const act = useCallback((action: BrowserAction) => {
    usedAt.current = Date.now();
    queue.current.push(action);
    wake.current();
  }, []);

  useEffect(() => {
    if (!request) return;
    act({ type: "new", url: request });
    onRequestTaken();
  }, [act, request, onRequestTaken]);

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
        const used =
          works.current || Date.now() - usedAt.current < UNUSED_AFTER_MS;
        if (action || (used && !document.hidden)) {
          try {
            const slow = action?.type === "new" || action?.type === "keep";
            setBusy(slow ? action.type : null);
            if (action) {
              setKept(false);
              setActionError(null);
            }
            const next = await viewBrowser(
              taskId,
              instanceId,
              action,
              stop.signal
            );
            if (action?.type === "keep" && !next.error) {
              setKept(next.kept === true);
              if (!next.kept) next.error = t("nothingToKeep");
            }
            setFrame(next);
            setError(null);
            if (action) setActionError(next.error ?? null);
            every = next.open ? OPEN_EVERY_MS : CLOSED_EVERY_MS;
          } catch (err) {
            if (stop.signal.aborted) return;
            console.error("Task browser:", err);
            (action ? setActionError : setError)(formatApiError(err));
            every = CLOSED_EVERY_MS;
          } finally {
            if (!stop.signal.aborted) setBusy(null);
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
  }, [taskId, instanceId, t]);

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
    <>
      {pages.length > 1 && (
        <div className="flex h-9 shrink-0 items-center gap-1 overflow-x-auto border-b px-1.5">
          {pages.map((page) => (
            <div key={page.pageId} className="flex shrink-0 items-center">
              <Button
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
              <Button
                size="icon"
                variant="ghost"
                className="h-5 w-5 text-muted-foreground"
                aria-label={t("closePage", { name: page.title || page.url })}
                onClick={() => act({ type: "close", pageId: page.pageId })}
              >
                <X className="h-3 w-3" />
              </Button>
            </div>
          ))}
        </div>
      )}

      <form
        className="flex shrink-0 items-center gap-1 border-b px-1.5 py-1"
        onSubmit={(event) => {
          event.preventDefault();
          const url = address?.trim();
          if (url) act({ type: open ? "open" : "new", url });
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
          className="h-7 text-caption"
          aria-label={t("address")}
          placeholder={t("address")}
          disabled={!frame}
          value={address ?? frame?.url ?? ""}
          onChange={(event) => setAddress(event.target.value)}
          onFocus={(event) => event.target.select()}
          onBlur={() => setAddress(null)}
        />
        {keepsLogin && (
          <Button
            type="button"
            size="xs"
            variant="outline"
            title={t("keepHint")}
            disabled={!open || busy !== null}
            isLoading={busy === "keep"}
            onClick={() => act({ type: "keep" })}
          >
            {busy !== "keep" && <KeyRound />}
            {t("keep")}
          </Button>
        )}
      </form>

      {kept && (
        <p role="status" className="note px-3 py-1.5">
          {t("keptNote")}
        </p>
      )}

      {(actionError ?? error) && (
        <FormError className="m-2">{actionError ?? error}</FormError>
      )}

      {open && frame.image ? (
        <div
          role="application"
          aria-label={t("page")}
          tabIndex={0}
          className="min-h-0 flex-1 overflow-auto bg-muted outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
          onPointerMove={() => {
            usedAt.current = Date.now();
          }}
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
        <p className="m-auto max-w-xs px-4 text-center text-body text-muted-foreground">
          {busy === "new" ? t("starting") : frame ? t("closed") : t("opening")}
        </p>
      )}
    </>
  );
}
