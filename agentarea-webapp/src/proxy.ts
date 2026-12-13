import { NextRequest, NextResponse } from "next/server";
import { env } from "@/env";
import {
  PAGE_VIEW_IDENTITY_HEADER,
  PAGE_VIEW_PATH_HEADER,
} from "@/lib/analytics/route-pattern";
import {
  getLiveSessionIdentityId,
  isProtectedRoute,
  loginRedirectPath,
} from "@/lib/auth-session";
import { isAuthFlowPath, isDeclaredCrawler } from "@/lib/crawler-gate";
import { createOryMiddleware } from "@/lib/ory/middleware";
import { SETTINGS_RETURN_COOKIE, settingsEntryHop } from "@/lib/settings-entry";
import {
  allWorkspacesTarget,
  workspaceSlugFromPath,
} from "@/lib/workspace-routes";
import { WORKSPACE_REFERENCE_HEADER } from "@/lib/workspaces";
import oryConfig from "@/ory.config";

/**
 * Scope a `/w/{slug}/...` request to its workspace. Pages, RSC fetches and
 * server actions (which post to the page URL) all read the header set here;
 * a client-supplied value is overwritten so the URL is the only source. The
 * page-view headers are overwritten the same way.
 */
function scopeToWorkspace(
  request: NextRequest,
  slug: string,
  identityId: string | null
) {
  const headers = new Headers(request.headers);
  headers.set(WORKSPACE_REFERENCE_HEADER, slug);
  headers.set(PAGE_VIEW_PATH_HEADER, request.nextUrl.pathname);
  if (identityId) {
    headers.set(PAGE_VIEW_IDENTITY_HEADER, identityId);
  } else {
    headers.delete(PAGE_VIEW_IDENTITY_HEADER);
  }
  return NextResponse.next({ request: { headers } });
}

/**
 * Pass a request off any workspace page through without a client-supplied
 * workspace header, so server code only ever sees a slug taken from the URL.
 */
function unscoped(request: NextRequest) {
  const headers = new Headers(request.headers);
  headers.delete(WORKSPACE_REFERENCE_HEADER);
  headers.delete(PAGE_VIEW_PATH_HEADER);
  headers.delete(PAGE_VIEW_IDENTITY_HEADER);
  return NextResponse.next({ request: { headers } });
}

/** A GET of a page — loaded by the browser or fetched by the router — not a server action. */
function isPageGet(request: NextRequest) {
  return request.method === "GET";
}

/**
 * The router fetching a page's RSC payload, as opposed to the browser loading
 * it. Next hides its own RSC headers from the proxy; the browser's
 * Sec-Fetch-Mode still tells a fetch from a navigation.
 */
function isRouterFetch(request: NextRequest) {
  const mode = request.headers.get("sec-fetch-mode");
  return mode !== null && mode !== "navigate";
}

/** Where a browser reaches Kratos: its public URL, else our own /self-service. */
function kratosBrowserUrl(request: NextRequest) {
  if (env.ORY_BROWSER_URL) return env.ORY_BROWSER_URL;
  const protocol = request.headers.get("x-forwarded-proto") ?? "http";
  return `${protocol}://${request.headers.get("host")}`;
}

// What NextResponse.next() marks a pass-through with, as opposed to a response
// the Ory proxy produced itself.
const PASS_THROUGH_MARKER = "x-middleware-next";

// This function can be marked `async` if using `await` inside
// The middleware automatically reads ORY_SDK_URL from environment variables
export const proxy = async (request: Request) => {
  // A crawler on a sign-in path would start a Kratos flow per request; see
  // crawler-gate.ts.
  if (
    isAuthFlowPath(new URL(request.url).pathname) &&
    isDeclaredCrawler(request.headers.get("user-agent"))
  ) {
    return new Response(null, {
      status: 403,
      headers: { "X-Robots-Tag": "noindex, nofollow" },
    });
  }

  // Redirect /self-service requests from the current host to ORY_BROWSER_URL if necessary
  const currentHost = request.headers.get("host");
  const publicOryUrl = env.ORY_BROWSER_URL;
  if (
    currentHost &&
    publicOryUrl &&
    new URL(publicOryUrl).host !== currentHost &&
    (request.url.startsWith(`http://${currentHost}/self-service`) ||
      request.url.startsWith(`https://${currentHost}/self-service`))
  ) {
    const originalUrl = new URL(request.url);
    const redirectUrl = new URL(publicOryUrl);
    redirectUrl.pathname = originalUrl.pathname;
    redirectUrl.search = originalUrl.search;
    redirectUrl.hash = originalUrl.hash;
    return Response.redirect(redirectUrl.toString(), 307);
  }

  // Single authoritative auth gate. Validated with the SAME criterion the API
  // depends on (tokenize_as=agentarea_jwt) so the rendered shell and the API
  // Authorization can never diverge into a "zombie logged-in" state.
  const nextReq = request as NextRequest;
  const pathname = nextReq.nextUrl.pathname;
  if (pathname === "/app-sandbox") {
    return unscoped(nextReq);
  }
  let identityId: string | null = null;
  if (isProtectedRoute(pathname)) {
    identityId = await getLiveSessionIdentityId(nextReq.headers.get("cookie"), {
      orySdkUrl: env.ORY_SDK_URL,
    });
    if (!identityId) {
      const loginUrl = new URL(
        loginRedirectPath(pathname, nextReq.nextUrl.search),
        nextReq.url
      );
      const res = NextResponse.redirect(loginUrl);
      // best-effort clear; fresh login overwrites it regardless. The cookie Domain is
      // configured in the Kratos chart and not known to the webapp, so a Domain-scoped
      // cookie may not match here — the redirect + re-login still self-heals the zombie state.
      res.cookies.delete({ name: "ory_kratos_session", path: "/" });
      return res;
    }
  }

  // The settings page's trip through Kratos, answered before anything renders;
  // see settings-entry.ts.
  const settingsHop = settingsEntryHop(nextReq.nextUrl, {
    kratosBrowserUrl: kratosBrowserUrl(nextReq),
    returnWorkspace: nextReq.cookies.get(SETTINGS_RETURN_COOKIE)?.value,
  });
  if (settingsHop?.kind === "to-workspace") {
    return NextResponse.redirect(new URL(settingsHop.location, nextReq.url));
  }

  const slug = workspaceSlugFromPath(pathname);
  if (slug) {
    if (settingsHop?.kind !== "to-kratos") {
      return scopeToWorkspace(nextReq, slug, identityId);
    }
    // An RSC fetch cannot follow a redirect to Kratos' origin. A response
    // that is not an RSC payload makes the router load the URL as a page
    // instead, which then takes the redirect. Either way remember where the
    // trip started.
    const response = !isPageGet(nextReq)
      ? scopeToWorkspace(nextReq, slug, identityId)
      : isRouterFetch(nextReq)
        ? new NextResponse(null, { status: 204 })
        : NextResponse.redirect(settingsHop.location);
    response.cookies.set(SETTINGS_RETURN_COOKIE, settingsHop.workspace, {
      path: "/settings",
      httpOnly: true,
      sameSite: "lax",
      maxAge: 60 * 60,
    });
    return response;
  }

  // An all-workspaces page with an item open acts in that item's workspace;
  // the URL stays the only source, and the API still checks membership.
  const opened = allWorkspacesTarget(pathname, nextReq.nextUrl.search);
  if (opened) {
    return scopeToWorkspace(nextReq, opened, identityId);
  }

  const response = await createOryMiddleware(oryConfig)(nextReq);
  return response.headers.has(PASS_THROUGH_MARKER)
    ? unscoped(nextReq)
    : response;
};

export const config = {
  matcher: [
    "/((?!api|_next/static|_next/image|favicon.ico|robots.txt|.*\\.(?:svg|png|jpg|jpeg|gif|webp)$).*)",
  ],
};
