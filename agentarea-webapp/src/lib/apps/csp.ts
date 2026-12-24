import type { McpUiResourceCsp } from "@modelcontextprotocol/ext-apps";

const UNSAFE_DOMAIN_CHARACTERS = /[\s;'"`]/;

function sanitizeDomains(domains: string[] | undefined): string[] {
  return (domains ?? []).filter(
    (domain): domain is string =>
      typeof domain === "string" &&
      domain.length > 0 &&
      !UNSAFE_DOMAIN_CHARACTERS.test(domain)
  );
}

function joinDirective(name: string, sources: string[]): string {
  return [name, ...sources].join(" ");
}

/**
 * Build the HTTP CSP used by the dedicated Apps sandbox origin.
 *
 * Domain declarations are treated as data, not directives: values that could
 * terminate a directive or inject a CSP keyword are omitted.
 */
export function buildSandboxCsp(
  csp: McpUiResourceCsp | undefined,
  appOrigin: string
): string {
  const resources = sanitizeDomains(csp?.resourceDomains);
  const connect = sanitizeDomains(csp?.connectDomains);
  const frames = sanitizeDomains(csp?.frameDomains);
  const baseUris = sanitizeDomains(csp?.baseUriDomains);
  const safeAppOrigin = sanitizeDomains([appOrigin])[0] ?? "'none'";

  return [
    "default-src 'none'",
    // The app already runs arbitrary inline script in its own origin, so eval
    // grants it nothing new; view libraries that compile templates (Cesium's
    // Knockout bindings) need it. The ext-apps reference host allows it too.
    joinDirective("script-src", [
      "'self'",
      "'unsafe-inline'",
      "'unsafe-eval'",
      ...resources,
    ]),
    joinDirective("style-src", ["'self'", "'unsafe-inline'", ...resources]),
    joinDirective("img-src", ["'self'", "data:", ...resources]),
    joinDirective("media-src", ["'self'", "data:", ...resources]),
    joinDirective("font-src", ["'self'", "data:", ...resources]),
    connect.length > 0
      ? joinDirective("connect-src", connect)
      : "connect-src 'none'",
    joinDirective("worker-src", ["'self'", "blob:", ...resources]),
    frames.length > 0 ? joinDirective("frame-src", frames) : "frame-src 'none'",
    baseUris.length > 0
      ? joinDirective("base-uri", baseUris)
      : "base-uri 'self'",
    `frame-ancestors ${safeAppOrigin}`,
  ].join("; ");
}

const HOST_SOURCE =
  /^(?:(https?|wss?):\/\/)?(\*|(?:\*\.)?[a-z0-9.-]+)(:(?:\d+|\*))?(?:\/.*)?$/i;

/**
 * The Connection-Allowlist of the Apps sandbox: the browser opens connections
 * only to the domains `csp` declares, none without one. The CSP beside it
 * cannot do that alone: it governs what a page fetches, not WebRTC, nor the
 * connection a browser opens ahead of a navigation the CSP then refuses, and
 * either carries data out.
 *
 * A path stays with the CSP, which checks it, and so do redirects: it holds
 * every hop to the declared domains, while this header alone would refuse the
 * redirect a CDN answers with.
 */
export function buildConnectionAllowlist(
  csp: McpUiResourceCsp | undefined
): string {
  const patterns = new Set<string>();
  for (const source of [
    ...(csp?.resourceDomains ?? []),
    ...(csp?.connectDomains ?? []),
    ...(csp?.frameDomains ?? []),
  ]) {
    const web = (scheme: string) => scheme.toLowerCase().replace("ws", "http");
    const any = /^(https?|wss?):$/i.exec(source);
    if (any) {
      patterns.add(`"${web(any[1])}://*:*"`);
      continue;
    }
    const found = HOST_SOURCE.exec(source);
    if (!found) continue;
    const [, scheme, host, port = ""] = found;
    // Without a scheme the CSP goes by the page's own, http on a local stand.
    for (const one of scheme ? [web(scheme)] : ["https", "http"]) {
      patterns.add(`"${one}://${host}${port}"`);
    }
  }
  if (patterns.size === 0) return "()";
  return `(${[...patterns].join(" ")});redirects=allow`;
}
