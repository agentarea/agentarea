"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import type { CallToolResult } from "@modelcontextprotocol/client";
import {
  AppBridge,
  PostMessageTransport,
  type McpUiHostContext,
} from "@modelcontextprotocol/ext-apps/app-bridge";
import {
  callMcpAppToolAction,
  startMcpAppAction,
} from "@/app/w/[workspace]/(main)/apps/actions";
import {
  parseMcpAppLink,
  parseMcpFileLink,
  type McpAppLink,
} from "@/lib/apps/links";
import type { McpAppUiResource } from "@/lib/apps/mcp/tools";
import {
  MCP_UI_STYLE_TOKEN_NAMES,
  mcpUiStyleVariablesFromTokens,
} from "@/lib/apps/styles";
import { cn } from "@/lib/utils";
import {
  openSandboxProxy,
  SandboxConfigurationError,
  sandboxProxy,
} from "./sandbox";

const HOST_INFO = {
  name: "AgentArea MCP Apps",
  version: "0.1.0",
} as const;
// An app that throws before connecting (a blocked script, a bad bundle) never
// initializes; without a bound the page would say "Loading" forever.
const APP_INITIALIZE_TIMEOUT_MS = 30_000;
// An inline frame takes the height its app reports, within these bounds.
const INLINE_MIN_HEIGHT = 160;
const INLINE_MAX_HEIGHT = 640;
const INLINE_INITIAL_HEIGHT = 360;

type McpAppFrameProps = {
  instanceId: string;
  /** The folder the app is opened in; its tools are then read through it. */
  projectId?: string;
  toolName: string;
  title: string;
  resource: McpAppUiResource;
  /** Must keep its identity between renders: a new object restarts the app. */
  entryArguments: Record<string, unknown>;
  /**
   * The entry tool's result when the call already ran, as an agent's call in a
   * conversation did; the frame then shows it instead of calling the tool.
   * Must keep its identity between renders, like `entryArguments`.
   */
  toolResult?: CallToolResult;
  /** "inline" sizes the frame to its app, for a frame inside a conversation. */
  displayMode?: "inline" | "fullscreen";
  /** Receives the app's links to other UIs of its connection; without it they are refused. */
  onOpenApp?: (link: McpAppLink) => void;
  /** Receives the app's links to files of the folder it is opened in; without it they are refused. */
  onOpenFile?: (path: string) => void;
};

// next-themes puts the theme class on <html> in its own effect, which runs
// after this component's effects, so the theme and the tokens are both read
// from the DOM rather than from `useTheme()`.
function readHostAppearance(): Pick<McpUiHostContext, "theme" | "styles"> {
  const root = document.documentElement;
  const computed = getComputedStyle(root);
  const tokens = Object.fromEntries(
    MCP_UI_STYLE_TOKEN_NAMES.map((name) => [
      name,
      computed.getPropertyValue(name),
    ])
  );
  return {
    theme: root.classList.contains("dark") ? "dark" : "light",
    styles: { variables: mcpUiStyleVariablesFromTokens(tokens) },
  };
}

export default function McpAppFrame({
  instanceId,
  projectId,
  toolName,
  title,
  resource,
  entryArguments,
  toolResult,
  displayMode = "fullscreen",
  onOpenApp,
  onOpenFile,
}: McpAppFrameProps) {
  const t = useTranslations("AppsPage");
  const onOpenAppRef = useRef(onOpenApp);
  onOpenAppRef.current = onOpenApp;
  const onOpenFileRef = useRef(onOpenFile);
  onOpenFileRef.current = onOpenFile;
  const iframeRef = useRef<HTMLIFrameElement>(null);
  const bridgeRef = useRef<AppBridge | null>(null);
  const [status, setStatus] = useState<"loading" | "running" | "error">(
    "loading"
  );
  const [inlineHeight, setInlineHeight] = useState(INLINE_INITIAL_HEIGHT);
  const [failure, setFailure] = useState<{
    title: "configurationError" | "resourceError" | "toolError";
    message: string;
  } | null>(null);

  useEffect(() => {
    const iframe = iframeRef.current;
    if (!iframe) return;

    let disposed = false;
    let connected = false;
    let initialized = false;
    const { csp, permissions } = resource;

    const fail = (
      reason: unknown,
      title: "configurationError" | "resourceError" = "resourceError"
    ) => {
      if (disposed) return;
      setFailure({
        title,
        message: reason instanceof Error ? reason.message : String(reason),
      });
      setStatus("error");
      console.error("MCP App failed", reason);
    };

    let proxy: ReturnType<typeof sandboxProxy>;
    try {
      proxy = sandboxProxy(csp);
    } catch (error) {
      fail(
        error,
        error instanceof SandboxConfigurationError
          ? "configurationError"
          : "resourceError"
      );
      return;
    }
    const { ready: proxyReady, cancel: cancelProxyReady } = openSandboxProxy(
      iframe,
      proxy
    );

    const start = async () => {
      await proxyReady;
      if (disposed || !iframe.contentWindow) return;

      const hostContext: McpUiHostContext = {
        ...readHostAppearance(),
        platform: "web",
        displayMode,
        availableDisplayModes: [displayMode],
        ...(displayMode === "inline"
          ? {
              containerDimensions: {
                width: iframe.clientWidth,
                maxHeight: INLINE_MAX_HEIGHT,
              },
            }
          : {}),
      };
      const bridge = new AppBridge(
        null,
        HOST_INFO,
        { serverTools: {}, openLinks: {} },
        { hostContext }
      );
      bridgeRef.current = bridge;

      // A failed call is the app's to handle: it arrives as an MCP tool error
      // for its own request, and the app keeps running.
      bridge.oncalltool = async (params) =>
        callMcpAppToolAction(
          instanceId,
          params.name,
          params.arguments ?? {},
          projectId
        );
      // Fullscreen: the frame fills the page and the app scrolls inside it.
      // Applying reported content heights there stretched the frame past its
      // clipped container and cut tall apps off. Inline, the frame follows them.
      if (displayMode === "inline") {
        bridge.addEventListener("sizechange", ({ height }) => {
          if (disposed || height == null) return;
          setInlineHeight(
            Math.min(INLINE_MAX_HEIGHT, Math.max(INLINE_MIN_HEIGHT, height))
          );
        });
      }
      bridge.onopenlink = async ({ url }) => {
        const appLink = parseMcpAppLink(url);
        if (appLink) {
          if (!onOpenAppRef.current) return { isError: true };
          onOpenAppRef.current(appLink);
          return {};
        }
        const filePath = parseMcpFileLink(url);
        if (filePath) {
          if (!onOpenFileRef.current) return { isError: true };
          onOpenFileRef.current(filePath);
          return {};
        }
        try {
          const target = new URL(url);
          if (target.protocol !== "http:" && target.protocol !== "https:") {
            return { isError: true };
          }
          window.open(target.href, "_blank", "noopener,noreferrer");
          return {};
        } catch {
          return { isError: true };
        }
      };
      // Only problems reach the host console; an app's info and debug chatter
      // stays inside its own frame's devtools.
      bridge.onloggingmessage = ({ level, data }) => {
        if (level === "warning") console.warn("[MCP App]", data);
        else if (["error", "critical", "alert", "emergency"].includes(level)) {
          console.error("[MCP App]", data);
        }
      };
      const initializedPromise = new Promise<void>((resolve, reject) => {
        const timer = window.setTimeout(
          () => reject(new Error("The app did not start within 30 seconds")),
          APP_INITIALIZE_TIMEOUT_MS
        );
        bridge.oninitialized = () => {
          window.clearTimeout(timer);
          initialized = true;
          resolve();
        };
      });

      await bridge.connect(
        new PostMessageTransport(iframe.contentWindow, iframe.contentWindow)
      );
      connected = true;
      await bridge.sendSandboxResourceReady({
        html: resource.html,
        csp,
        permissions,
      });
      await initializedPromise;
      if (disposed) return;

      await bridge.sendHostContextChange(readHostAppearance());
      await bridge.sendToolInput({ arguments: entryArguments });
      setStatus("running");

      if (toolResult) {
        await bridge.sendToolResult(toolResult);
        return;
      }
      const started = await startMcpAppAction(
        instanceId,
        toolName,
        entryArguments,
        projectId
      ).catch((error: unknown) => ({
        ok: false as const,
        error: error instanceof Error ? error.message : String(error),
      }));
      if (disposed) return;
      if (started.ok) {
        await bridge.sendToolResult(started.result);
      } else {
        setFailure({ title: "toolError", message: started.error });
        setStatus("error");
        await bridge.sendToolCancelled({ reason: started.error });
      }
    };

    start().catch(fail);

    return () => {
      disposed = true;
      cancelProxyReady();
      const bridge = bridgeRef.current;
      bridgeRef.current = null;
      if (!bridge) return;

      void (async () => {
        try {
          if (
            connected &&
            initialized &&
            typeof bridge.teardownResource === "function"
          ) {
            await bridge.teardownResource({});
          }
        } catch (teardownError) {
          console.error("MCP App teardown failed", teardownError);
        } finally {
          await bridge.close();
        }
      })();
    };
  }, [
    displayMode,
    entryArguments,
    instanceId,
    projectId,
    resource,
    toolName,
    toolResult,
  ]);

  useEffect(() => {
    const bridge = bridgeRef.current;
    if (!bridge || status !== "running") return;
    const observer = new MutationObserver(() => {
      void bridge.sendHostContextChange(readHostAppearance());
    });
    observer.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["class", "style"],
    });
    return () => observer.disconnect();
  }, [status]);

  return (
    <div
      className={cn(
        "relative flex flex-col overflow-hidden bg-background",
        displayMode === "inline" ? "shrink-0" : "min-h-0 flex-1"
      )}
      style={displayMode === "inline" ? { height: inlineHeight } : undefined}
    >
      <iframe
        sandbox="allow-scripts allow-same-origin allow-forms"
        ref={iframeRef}
        title={title}
        className="h-full min-h-0 w-full flex-1 border-0"
        aria-busy={status === "loading"}
      />
      {status === "loading" && (
        <div className="absolute inset-0 flex items-center justify-center bg-background/90 text-body text-muted-foreground">
          {t("loading")}
        </div>
      )}
      {status === "error" && failure && (
        <div className="absolute inset-0 flex items-center justify-center bg-background/95 p-6">
          <div
            className="max-w-lg rounded-lg border border-destructive/30 bg-destructive/5 p-5 text-body text-status-danger"
            role="alert"
          >
            <p className="font-medium">{t(failure.title)}</p>
            <p className="mt-2 break-words">{failure.message}</p>
          </div>
        </div>
      )}
    </div>
  );
}
