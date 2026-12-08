import type { McpUiResourceCsp } from "@modelcontextprotocol/ext-apps/app-bridge";

const SANDBOX_PATH = "/app-sandbox";
const SANDBOX_PROXY_READY = "ui/notifications/sandbox-proxy-ready";
const SANDBOX_RESOURCE_READY = "ui/notifications/sandbox-resource-ready";
const PROXY_READY_TIMEOUT_MS = 15_000;

/** The Apps sandbox origin is missing, malformed or the app's own. */
export class SandboxConfigurationError extends Error {}

type RuntimeConfig = {
  AGENTAREA_MCP_APPS_ORIGIN?: string;
};

function runtimeConfig(): RuntimeConfig {
  return (window as Window & { __ENV__?: RuntimeConfig }).__ENV__ ?? {};
}

/**
 * The sandbox proxy page on the Apps origin, under the CSP `csp` declares (the
 * restrictive default without one). Throws SandboxConfigurationError when the
 * origin would let the page reach the app.
 */
export function sandboxProxy(csp?: McpUiResourceCsp): {
  origin: string;
  url: string;
} {
  const value = runtimeConfig().AGENTAREA_MCP_APPS_ORIGIN?.trim();
  if (!value) {
    throw new SandboxConfigurationError("Apps sandbox origin is not configured");
  }
  let origin: string;
  try {
    origin = new URL(value).origin;
  } catch {
    throw new SandboxConfigurationError("Apps sandbox origin is invalid");
  }
  if (origin === window.location.origin) {
    throw new SandboxConfigurationError(
      "Apps sandbox must use a different origin"
    );
  }
  const url = new URL(SANDBOX_PATH, origin);
  if (csp) url.searchParams.set("csp", JSON.stringify(csp));
  return { origin, url: url.href };
}

/**
 * Points `iframe` at the proxy. `ready` settles once the proxy says it can take
 * a document, or rejects after a timeout or on `cancel`.
 */
export function openSandboxProxy(
  iframe: HTMLIFrameElement,
  proxy: { origin: string; url: string }
): { ready: Promise<void>; cancel: () => void } {
  let cancel = () => {};
  const ready = new Promise<void>((resolve, reject) => {
    const onMessage = (event: MessageEvent) => {
      if (
        event.source !== iframe.contentWindow ||
        event.origin !== proxy.origin ||
        event.data?.method !== SANDBOX_PROXY_READY
      ) {
        return;
      }
      cleanup();
      cancel = () => {};
      resolve();
    };
    const timer = window.setTimeout(() => {
      cleanup();
      cancel = () => {};
      reject(new Error("Timed out waiting for the Apps sandbox"));
    }, PROXY_READY_TIMEOUT_MS);
    const cleanup = () => {
      window.clearTimeout(timer);
      window.removeEventListener("message", onMessage);
    };
    cancel = () => {
      cleanup();
      reject(new Error("Apps sandbox setup was cancelled"));
    };
    window.addEventListener("message", onMessage);
  });
  iframe.src = proxy.url;
  return { ready, cancel: () => cancel() };
}

/**
 * Hands a plain HTML document to a ready proxy. An MCP App goes through
 * AppBridge.sendSandboxResourceReady instead, which also opens the protocol.
 */
export function showInSandbox(
  iframe: HTMLIFrameElement,
  origin: string,
  html: string
): void {
  iframe.contentWindow?.postMessage(
    { jsonrpc: "2.0", method: SANDBOX_RESOURCE_READY, params: { html } },
    origin
  );
}
