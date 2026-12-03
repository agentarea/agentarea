import { headers } from "next/headers";
import { notFound, redirect } from "next/navigation";
import { ViewerCapabilitiesProvider } from "@/components/ViewerCapabilities";
import { CurrencyProvider } from "@/hooks/useCurrency";
import { PAGE_VIEW_PATH_HEADER } from "@/lib/analytics/route-pattern";
import { getPricingCurrency } from "@/lib/api-dashboard";
import { workspaceAccessRedirect } from "@/lib/workspace-access";
import { getViewerCapabilities, getWorkspaces } from "@/lib/workspace-context";
import { stripWorkspacePrefix, workspacePath } from "@/lib/workspace-routes";

/**
 * The URL names the workspace. A slug the caller is not a member of is a
 * missing page, never a silent switch to another workspace.
 */
export default async function WorkspaceLayout({
  children,
  params,
}: {
  children: React.ReactNode;
  params: Promise<{ workspace: string }>;
}) {
  const [{ workspace }, workspaces] = await Promise.all([
    params,
    getWorkspaces(),
  ]);
  const active = workspaces.find((candidate) => candidate.slug === workspace);
  if (!active) {
    notFound();
  }
  // A person with selected-folder access is sent to the folders; every other
  // page would answer them 403.
  const pagePath = (await headers()).get(PAGE_VIEW_PATH_HEADER);
  const away = workspaceAccessRedirect(
    active.access,
    stripWorkspacePrefix(pagePath ?? "")
  );
  if (pagePath && away) redirect(workspacePath(workspace, away));

  const [capabilities, pricingCurrency] = await Promise.all([
    getViewerCapabilities(),
    active.access === "selected"
      ? ({ ok: false } as const)
      : getPricingCurrency(),
  ]);
  return (
    <ViewerCapabilitiesProvider capabilities={capabilities}>
      <CurrencyProvider
        currency={pricingCurrency.ok ? pricingCurrency.currency : null}
      >
        {children}
      </CurrencyProvider>
    </ViewerCapabilitiesProvider>
  );
}
