// Dashboard-specific fetcher for server-only callers.

import "server-only";
import { cache } from "react";
import type {
  AgentOverviewResponse,
  BalanceResponse,
  ConnectionList,
  DashboardResponse,
  SidebarPins,
  WorkspaceSettingsResponse,
} from "@/api/client";
import { env } from "@/env";
import { requestOriginHeaders } from "@/lib/client-origin";
import type { BalanceState } from "./balance";
import { getAuthToken } from "./getAuthToken";
import { getRequestWorkspaceSlug } from "./workspace-context";
import { fillWorkspace } from "./workspace-url";

/** `workspace` names the workspace when it is not the page's (an all-workspaces page). */
async function authedFetch(
  path: string,
  init?: RequestInit,
  workspace?: string
) {
  const token = await getAuthToken();
  if (!token) {
    throw new Error(`[Dashboard Client] ${path} - No auth token available`);
  }

  const headers = new Headers({
    ...(await requestOriginHeaders()),
    ...Object.fromEntries(new Headers(init?.headers)),
  });
  headers.set("Authorization", `Bearer ${token}`);

  if (init?.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  const url = fillWorkspace(
    `${env.AGENTAREA_API_URL}${path}`,
    workspace ?? (await getRequestWorkspaceSlug())
  );
  return fetch(url, {
    ...init,
    headers,
    cache: "no-store",
  });
}

export type DashboardResult<T> = {
  data?: T;
  error?: unknown;
  status: number;
};

/** A failed request keeps its status and the API's own error body. */
async function request<T>(
  path: string,
  init?: RequestInit,
  workspace?: string
): Promise<DashboardResult<T>> {
  const res = await authedFetch(path, init, workspace);
  if (res.ok) return { data: (await res.json()) as T, status: res.status };

  const body = await res.text();
  let error: unknown = body || undefined;
  try {
    error = body ? JSON.parse(body) : undefined;
  } catch {
    // Not JSON: the raw text is the reason.
  }
  return { error, status: res.status };
}

export function getDashboard(workspace?: string) {
  return request<DashboardResponse>(
    "/v1/workspaces/{workspace}/dashboard",
    undefined,
    workspace
  );
}

/** What is pinned in a workspace: by the caller, and for every member. */
export function getPins(whose: "mine" | "shared", workspace?: string) {
  return request<SidebarPins>(
    `/v1/workspaces/{workspace}/${whose === "mine" ? "me/pins" : "pins"}`,
    undefined,
    workspace
  );
}

/** The MCP connections the caller may use in a workspace, apps among them. */
export function getMcpConnections(workspace?: string) {
  return request<ConnectionList>(
    "/v1/workspaces/{workspace}/connections?kind=mcp&limit=1000",
    undefined,
    workspace
  );
}

/** The workspace layout and the dashboard both ask; one request per render. */
export const getBalance = cache(async (): Promise<BalanceState> => {
  const result = await request<BalanceResponse | null>(
    "/v1/workspaces/{workspace}/balance"
  );
  if (result.status !== 200) return { status: "error" };
  return result.data
    ? { status: "ready", balance: result.data }
    : { status: "none" };
});

export function getWorkspaceSettings() {
  return request<WorkspaceSettingsResponse>(
    "/v1/workspaces/{workspace}/settings"
  );
}

export function getAgentOverview(agentId: string) {
  return request<AgentOverviewResponse>(
    `/v1/workspaces/{workspace}/agents/${encodeURIComponent(agentId)}/overview`
  );
}

export function updateWorkspaceSettings(monthly_cap_usd: number | null) {
  return request<WorkspaceSettingsResponse>(
    "/v1/workspaces/{workspace}/settings",
    {
      method: "PUT",
      body: JSON.stringify({ monthly_cap_usd }),
    }
  );
}

/**
 * The workspace's billing currency (C2, `GET /v1/pricing/currency`). Never
 * guesses on failure — callers must treat `{ ok: false }` as "currency
 * unknown" and render money without a currency symbol (see formatMoney in
 * @/lib/money), never silently assume USD: on a non-USD deployment that
 * would mislabel every amount by the fx rate.
 */
export type PricingCurrencyResult =
  | { ok: true; currency: string }
  | { ok: false };

export async function getPricingCurrency(): Promise<PricingCurrencyResult> {
  try {
    const res = await authedFetch("/v1/pricing/currency");
    if (!res.ok) return { ok: false };
    const data = await res.json();
    if (typeof data?.currency !== "string" || !data.currency) {
      return { ok: false };
    }
    return { ok: true, currency: data.currency };
  } catch {
    return { ok: false };
  }
}
