"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import FormError from "@/components/FormError";
import {
  openSandboxProxy,
  sandboxProxy,
  showInSandbox,
} from "@/components/McpAppFrame/sandbox";

/**
 * An HTML file rendered as a page, in the sandbox MCP Apps run in: on its own
 * origin, under the restrictive CSP, so it reaches neither the app nor the
 * network. Files beside it are not served there; a page shows what it inlines.
 */
export function HtmlPreview({ html, title }: { html: string; title: string }) {
  const t = useTranslations("FilesPage");
  const iframeRef = useRef<HTMLIFrameElement>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const iframe = iframeRef.current;
    if (!iframe) return;
    setError(null);
    let disposed = false;
    let proxy: ReturnType<typeof sandboxProxy>;
    try {
      proxy = sandboxProxy();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      return;
    }
    const { ready, cancel } = openSandboxProxy(iframe, proxy);
    ready
      .then(() => {
        if (!disposed) showInSandbox(iframe, proxy.origin, html);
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
  }, [html]);

  return (
    <div className="relative h-full w-full">
      <iframe
        ref={iframeRef}
        sandbox="allow-scripts allow-same-origin allow-forms"
        title={title}
        className="h-full w-full border-0 bg-white"
      />
      {error && (
        <div className="absolute inset-0 bg-background p-4">
          <FormError>{`${t("pageFailed")}: ${error}`}</FormError>
        </div>
      )}
    </div>
  );
}
