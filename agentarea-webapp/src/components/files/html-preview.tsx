"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { useTheme } from "next-themes";
import FormError from "@/components/FormError";
import {
  openSandboxProxy,
  sandboxHoldsData,
  sandboxProxy,
  showInSandbox,
  type SandboxProxy,
} from "@/components/McpAppFrame/sandbox";
import NoticeBanner from "@/components/NoticeBanner";
import { Button } from "@/components/ui/button";
import { useUser } from "@/hooks/useUser";
import {
  useWorkspacePath,
  useWorkspaceRouter,
  useWorkspaceSlug,
} from "@/hooks/useWorkspaceNavigation";
import { formatApiError } from "@/lib/api-errors";
import { pageAppearance } from "@/lib/apps/appearance";
import type { PageApp } from "@/lib/apps/mcp/tools";
import { hasConsented, rememberConsent } from "@/lib/pages/consent";
import { limiter } from "@/lib/pages/limiter";
import {
  pageMessage,
  pageNeeds,
  type PageAnswer,
  type PageConnection,
  type PageMessage,
  type PageNeeds,
} from "@/lib/pages/live-page";
import { withPageApi } from "@/lib/pages/page-api";
import { collectUrls, pageLink } from "@/lib/pages/page-links";
import { answerCache, type PageReadRecord } from "@/lib/pages/page-reads";
import { appUrl } from "@/lib/sidebarPins";
import { WORKSPACE_REFERENCE_HEADER } from "@/lib/workspaces";
import {
  PageSourceMarks,
  PageSourcePanel,
  PageSourcesLine,
  PageSourcesRail,
  type OpenSource,
  type PageSource,
} from "./page-sources";

type Read = Extract<PageMessage, { method: "agentarea/read" }>;

function inspectPage(html: string): {
  needs: PageNeeds | null;
  problem: string | null;
} {
  try {
    return { needs: pageNeeds(html), problem: null };
  } catch (err) {
    return {
      needs: null,
      problem: err instanceof Error ? err.message : String(err),
    };
  }
}

const ASK_TIMEOUT_MS = 70_000;
/** Reads a page may ask for before the viewer decided. */
const MAX_WAITING = 200;
const MAX_ARGS_LENGTH = 64 * 1024;
const MAX_LISTED_READS = 100;

/** Shared by the screens and tiles open in this tab. */
const answers = answerCache(5 * 60_000, 60);

/** Asks one of the app's routes for a page; never rejects. */
async function ask(
  route: "connections" | "read",
  body: object,
  workspace: string | null
): Promise<PageAnswer> {
  try {
    const response = await fetch(`/api/pages/${route}`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        ...(workspace ? { [WORKSPACE_REFERENCE_HEADER]: workspace } : {}),
      },
      body: JSON.stringify(body),
      signal: AbortSignal.timeout(ASK_TIMEOUT_MS),
    });
    if (!response.headers.get("content-type")?.includes("json")) {
      throw new Error(`HTTP ${response.status}`);
    }
    return (await response.json()) as PageAnswer;
  } catch (err) {
    console.error(`A page's ${route} failed`, err);
    return { ok: false, error: formatApiError(err) };
  }
}

/** SHA-256 of `text`, null on an origin without https, where none is offered. */
async function digest(text: string): Promise<string | null> {
  if (!globalThis.crypto?.subtle) return null;
  const hash = await crypto.subtle.digest(
    "SHA-256",
    new TextEncoder().encode(text)
  );
  return Array.from(new Uint8Array(hash), (byte) =>
    byte.toString(16).padStart(2, "0")
  ).join("");
}

/**
 * An HTML file rendered as a page, in the sandbox MCP Apps run in: on its own
 * origin, under the restrictive CSP, so it reaches neither the app nor the
 * network. Files beside it are not served there; a page shows what it inlines.
 *
 * A page that declares which read-only tools of which connections it calls is
 * live: this component calls them for it, as the person looking at it and once
 * they allowed it. One content per mount: the parent remounts it for another.
 *
 * `app` makes it a screen of a published app: a version never changes, so what
 * was allowed on one of its screens holds for them all, in any browser. The
 * person who published it is not asked: it is their own code.
 */
export function HtmlPreview({
  html,
  title,
  app,
  compact = false,
}: {
  html: string;
  title: string;
  app?: PageApp;
  /** A small view on a dashboard: the question takes the place of the page. */
  compact?: boolean;
}) {
  const t = useTranslations("FilesPage");
  const { user, isLoaded } = useUser();
  const workspace = useWorkspaceSlug();
  const { resolvedTheme } = useTheme();
  const theme = resolvedTheme === "dark" ? "dark" : "light";
  const version = app ? `app:${app.id}@${app.version}` : null;
  const iframeRef = useRef<HTMLIFrameElement>(null);
  const { needs, problem } = useMemo(() => inspectPage(html), [html]);
  const [error, setError] = useState<string | null>(null);

  // What the declared names are to this viewer; null until that is known.
  const [found, setFound] = useState<{
    connections: PageConnection[];
    /** Why they could not be read at all. */
    unknown: string | null;
    sha: string | null;
  } | null>(null);
  useEffect(() => {
    if (!needs) return;
    let disposed = false;
    void Promise.all([
      ask(
        "connections",
        { reads: needs.reads, connections: needs.connections },
        workspace
      ),
      version ?? digest(html),
    ]).then(([answered, sha]) => {
      if (disposed) return;
      setFound({
        connections: answered.ok ? (answered.data as PageConnection[]) : [],
        unknown: answered.ok ? null : answered.error,
        sha,
      });
    });
    return () => {
      disposed = true;
    };
  }, [needs, html, version, workspace]);
  const consentTo = useMemo(
    () =>
      user && workspace && found?.sha
        ? {
            userId: user.id,
            workspace,
            sha: found.sha,
            connections: found.connections,
          }
        : null,
    [user, workspace, found]
  );
  const [decision, setDecision] = useState<boolean | null>(null);
  // In a browser that lets a page send data out, nothing is remembered for a
  // file: each opening is a decision about whoever could have changed it.
  const remembers = () => version !== null || sandboxHoldsData();
  const own = user !== null && app?.authorId === user.id;
  const allowed =
    decision ??
    (own || (consentTo !== null && remembers() && hasConsented(consentTo))
      ? true
      : null);
  const decide = (allow: boolean) => {
    setDecision(allow);
    if (allow && consentTo && remembers()) rememberConsent(consentTo);
  };

  // Null until the sandbox is there, or when it is not configured.
  const sandbox = useRef<SandboxProxy | null>(null);
  const answer = ({ session, id }: Read, body: PageAnswer) => {
    if (sandbox.current === null) return;
    iframeRef.current?.contentWindow?.postMessage(
      { method: "agentarea/answer", session, id, ...body },
      sandbox.current.target
    );
  };
  const refuse = (asked: Read, reason: string) =>
    answer(asked, { ok: false, error: reason });

  // What this opening of the page read, shown as its sources; and the web
  // addresses in it, the only ones it may open.
  const [reads, setReads] = useState<PageReadRecord[]>([]);
  const [source, setSource] = useState<OpenSource | null>(null);
  const [badLink, setBadLink] = useState<string | null>(null);
  const known = useRef(new Set<string>());
  const readBefore = useRef(new Set<string>());
  const lastRead = useRef(0);

  const router = useWorkspaceRouter();
  const inWorkspace = useWorkspacePath();
  const follow = (href: string, newTab: boolean) => {
    // Only a person's click opens anything, whatever the page's script says.
    if (!navigator.userActivation?.isActive) return;
    setBadLink(null);
    const link = pageLink(href);
    const path =
      link?.kind === "inside"
        ? link.path
        : link?.kind === "view" && app
          ? appUrl({ instanceId: app.id, slug: app.slug, toolName: link.view })
          : null;
    if (link?.kind === "source") {
      setSource({ connector: link.connector, tool: link.tool });
    } else if (path !== null) {
      if (newTab) window.open(inWorkspace(path), "_blank", "noopener");
      else router.push(path);
    } else if (link?.kind === "outside" && known.current.has(link.url)) {
      window.open(link.url, "_blank", "noopener,noreferrer");
    } else {
      setBadLink(href);
    }
  };

  const [limited] = useState(() => limiter(8, MAX_WAITING));
  const read = async (asked: Read) => {
    const { connector, tool, args } = asked;
    const connection = found?.connections.find((c) => c.declared === connector);
    if (!connection) {
      return refuse(
        asked,
        found?.unknown ?? t("pageNoConnection", { connector })
      );
    }
    if (!connection.tools.includes(tool)) {
      return refuse(asked, t("pageNoTool", { connector, tool }));
    }
    if (JSON.stringify(args).length > MAX_ARGS_LENGTH) {
      return refuse(asked, "The arguments are too large");
    }
    const id = ++lastRead.current;
    const record = { id, connector, tool, args, startedAt: Date.now() };
    setReads((all) => [
      ...all.slice(1 - MAX_LISTED_READS),
      { ...record, done: null },
    ]);
    const key = JSON.stringify([
      user?.id,
      workspace,
      connection.id,
      tool,
      args,
    ]);
    // The same read again on one screen is a refresh.
    const again = readBefore.current.has(key);
    readBefore.current.add(key);
    const {
      startedAt,
      at,
      answer: body,
    } = await answers(
      key,
      () =>
        limited(() =>
          ask("read", { connector: connection.id, tool, args }, workspace)
        ),
      again
    ).catch((err: Error) => ({
      startedAt: record.startedAt,
      at: Date.now(),
      answer: { ok: false as const, error: err.message },
    }));
    if (body.ok) collectUrls(body.data, known.current);
    setReads((all) =>
      all.map((each) =>
        each.id === id
          ? { ...record, startedAt, done: { at, answer: body } }
          : each
      )
    );
    answer(asked, body);
  };

  // Reads wait until it is known what they read and whether they may. With
  // nothing to allow there is nothing to ask, and each says why.
  const waiting = useRef<Read[]>([]);
  const nothing = found?.connections.length === 0;
  const settle = () => {
    if (found === null || (allowed === null && !nothing)) return;
    for (const asked of waiting.current.splice(0)) {
      if (allowed || nothing) void read(asked);
      else refuse(asked, t("pageReadRefused"));
    }
  };
  useEffect(settle);

  useEffect(() => {
    const onMessage = (event: MessageEvent) => {
      if (
        event.source !== iframeRef.current?.contentWindow ||
        event.origin !== sandbox.current?.origin
      ) {
        return;
      }
      const message = pageMessage(event.data);
      if (!message || !needs) return;
      if (message.method === "agentarea/open") {
        // Another opening: whoever asked before is gone.
        waiting.current = [];
        readBefore.current.clear();
        known.current.clear();
        setReads([]);
      } else if (message.method === "agentarea/link") {
        follow(message.href, message.newTab);
      } else if (
        !Object.hasOwn(needs.reads, message.connector) ||
        !needs.reads[message.connector].includes(message.tool)
      ) {
        const { connector, tool } = message;
        refuse(message, `The page does not declare ${connector}: ${tool}`);
      } else if (waiting.current.length >= MAX_WAITING) {
        refuse(message, "The page asks for too much at once");
      } else {
        waiting.current.push(message);
        settle();
      }
    };
    window.addEventListener("message", onMessage);
    return () => window.removeEventListener("message", onMessage);
  });

  const live = needs !== null;
  useEffect(() => {
    const iframe = iframeRef.current;
    if (!iframe) return;
    setError(null);
    let disposed = false;
    let proxy: SandboxProxy;
    try {
      proxy = sandboxProxy(undefined, live);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      return;
    }
    sandbox.current = proxy;
    const { ready, cancel } = openSandboxProxy(iframe, proxy);
    ready
      .then(async () => {
        const page = live
          ? withPageApi(html, theme, await pageAppearance())
          : html;
        if (!disposed) showInSandbox(iframe, proxy, page);
      })
      .catch((err: unknown) => {
        if (disposed) return;
        console.error("HTML preview failed", err);
        setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      disposed = true;
      cancel();
    };
  }, [html, live, theme]);

  // With no answer about them at all, none is said to be missing.
  const sources: PageSource[] =
    needs === null || found === null || found.unknown !== null
      ? []
      : Object.keys(needs.reads).map((declared) => ({
          declared,
          why: needs.why?.[declared],
          connection:
            found.connections.find((c) => c.declared === declared) ?? null,
        }));

  const asking = found !== null && !nothing && allowed === null && isLoaded;
  return (
    <div className="relative flex h-full w-full flex-col">
      {asking && compact && (
        <div className="absolute inset-0 z-10 flex flex-col items-center justify-center gap-2 overflow-y-auto bg-card p-3 text-center text-caption text-muted-foreground">
          <p>
            {t("pageReadAskShort", {
              names: found.connections.map(({ name }) => name).join(", "),
            })}
          </p>
          {!sandboxHoldsData() && <p>{t("pageReadUnguarded")}</p>}
          <Button size="xs" variant="outline" onClick={() => decide(true)}>
            {t("pageReadAllow")}
          </Button>
        </div>
      )}
      {asking && !compact && (
        <NoticeBanner
          tone="attention"
          className="m-3"
          title={t("pageReadAsk")}
          action={
            <span className="flex gap-2">
              <Button size="sm" variant="outline" onClick={() => decide(false)}>
                {t("pageReadRefuse")}
              </Button>
              <Button size="sm" onClick={() => decide(true)}>
                {t("pageReadAllow")}
              </Button>
            </span>
          }
        >
          {found.connections.map(({ id, declared, name, tools }) => (
            <p key={id}>
              {`«${name}»: ${tools.join(", ")}`}
              {needs?.why?.[declared] && (
                <span className="block text-foreground">
                  {t("pageReadWhy", { why: needs.why[declared] })}
                </span>
              )}
            </p>
          ))}
          {!sandboxHoldsData() && <p>{t("pageReadUnguarded")}</p>}
        </NoticeBanner>
      )}
      {problem && (
        <FormError className="m-3 w-auto">
          {`${t("pageNeedsWrong")}: ${problem}`}
        </FormError>
      )}
      {badLink !== null && (
        <FormError className="m-3 w-auto">
          {t("pageBadLink", { href: badLink })}
        </FormError>
      )}
      <div className="flex min-h-0 flex-1">
        <iframe
          ref={iframeRef}
          sandbox="allow-scripts allow-forms"
          title={title}
          className="min-h-0 min-w-0 flex-1 border-0 bg-card"
        />
        {!compact && sources.length > 0 && (
          <PageSourcesRail sources={sources} reads={reads} onOpen={setSource} />
        )}
      </div>
      {compact ? (
        <PageSourceMarks sources={sources} reads={reads} onOpen={setSource} />
      ) : (
        <PageSourcesLine sources={sources} reads={reads} onOpen={setSource} />
      )}
      <PageSourcePanel
        sources={sources}
        reads={reads}
        source={source}
        onClose={() => setSource(null)}
      />
      {error && (
        <div className="absolute inset-0 bg-background p-4">
          <FormError>{`${t("pageFailed")}: ${error}`}</FormError>
        </div>
      )}
    </div>
  );
}
