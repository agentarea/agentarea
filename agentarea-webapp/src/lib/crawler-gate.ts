/**
 * Crawlers have no business in the sign-in flows: every visit to a login or
 * recovery page starts a new Kratos flow (a database write), and some crawlers
 * ignore robots.txt. The proxy answers them 403 on these paths without asking
 * Kratos.
 */

// Paths that start or render a Kratos self-service flow.
const AUTH_FLOW_PREFIXES = ["/auth", "/self-service"];

/** A path that starts or renders a sign-in, sign-up or recovery flow. */
export function isAuthFlowPath(pathname: string): boolean {
  return AUTH_FLOW_PREFIXES.some(
    (prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`)
  );
}

/**
 * A declared crawler: it calls itself a bot, crawler or spider and links to
 * its own info page ("+https://…"), as crawlers do. Browsers never send the
 * "+http" link, so a phone model with "bot" in its name is not caught.
 */
export function isDeclaredCrawler(userAgent: string | null): boolean {
  if (!userAgent) return false;
  return (
    /(bot|crawler|spider)/i.test(userAgent) && /\+https?:\/\//i.test(userAgent)
  );
}
