"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import ContentBlock from "@/components/ContentBlock";
import EmptyState from "@/components/EmptyState";
import FormError from "@/components/FormError";
import ToolsScene from "@/components/illustrations/ToolsScene";
import SectionLoadError from "@/components/SectionLoadError";
import ToolbarRefreshButton from "@/components/ToolbarRefreshButton";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import type { MCPInstanceConsumer } from "@/lib/api";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { discoverMCPInstanceToolsAction as discoverMCPInstanceTools } from "@/lib/server-actions";
import { ToolsTable, ToolsToolbar } from "../../components/ToolsTable";
import type { ToolPoliciesResult } from "../../toolPolicyData";
import type { MCPInstance } from "../../types";
import { useToolFacets } from "../../useToolFacets";
import { useToolPolicyControls } from "../../useToolPolicyControls";
import { setToolPoliciesAction } from "../actions";

type Discovery =
  | { kind: "succeeded"; count: number }
  | { kind: "failed"; message: string }
  | null;

/**
 * The connection's tools, the workspace default policy of each (set by an
 * admin, read by everyone), who holds them, and a re-discover.
 */
export default function InstanceToolsView({
  instance,
  canEdit,
  consumers,
  consumersError,
  toolPolicies,
}: {
  instance: MCPInstance;
  /** Re-discovering changes the connection: only for a caller who may. */
  canEdit: boolean;
  consumers: MCPInstanceConsumer[] | null;
  consumersError: string | null;
  toolPolicies: ToolPoliciesResult;
}) {
  const t = useTranslations("MCPServersPage.instanceDetail");
  const router = useWorkspaceRouter();
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [discovery, setDiscovery] = useState<Discovery>(null);

  const tools = (instance.tools ??
    instance.json_spec?.available_tools ??
    []) as Array<{ name: string; description: string }>;
  const policy = useToolPolicyControls(toolPolicies, (names, value) =>
    setToolPoliciesAction(instance.id, names, value)
  );
  const facets = useToolFacets(tools, consumers, policy.policyOf);

  const handleRefresh = async () => {
    if (isRefreshing) return;
    setIsRefreshing(true);
    setDiscovery(null);
    try {
      const response = await discoverMCPInstanceTools(instance.id);
      if (response.error) {
        setDiscovery({
          kind: "failed",
          message: apiErrorMessage(response, t("tools.discoverFailed")),
        });
        return;
      }
      // The endpoint returns 200 with {tools, verification} even when verification
      // failed, so report based on the actual result, not the HTTP status.
      const result = response.data as
        | {
            tools?: unknown[];
            verification?: { status?: string; error?: { message?: string } };
          }
        | undefined;
      if (result?.verification?.status === "succeeded") {
        setDiscovery({ kind: "succeeded", count: result.tools?.length ?? 0 });
      } else {
        const reason = result?.verification?.error?.message;
        setDiscovery({
          kind: "failed",
          message: reason
            ? `${t("tools.discoverFailed")}: ${reason}`
            : t("tools.discoverUnverified"),
        });
      }
      router.refresh();
    } catch (err) {
      console.error("Failed to discover MCP instance tools", err);
      setDiscovery({
        kind: "failed",
        message: `${t("tools.discoverFailed")}: ${formatApiError(err)}`,
      });
    } finally {
      setIsRefreshing(false);
    }
  };

  return (
    <ContentBlock
      subheader={
        <ToolsToolbar
          facets={facets}
          controls={
            canEdit ? (
              <ToolbarRefreshButton
                onRefresh={handleRefresh}
                refreshing={isRefreshing}
              />
            ) : undefined
          }
        />
      }
    >
      <div className="space-y-4">
        {discovery?.kind === "failed" && (
          <FormError>{discovery.message}</FormError>
        )}
        {discovery?.kind === "succeeded" && (
          <p className="note" role="status">
            {t("tools.discovered", { count: discovery.count })}
          </p>
        )}
        {consumersError && <SectionLoadError message={consumersError} />}
        {toolPolicies.error && (
          <SectionLoadError message={toolPolicies.error} />
        )}
        {policy.error && <FormError>{policy.error}</FormError>}
        {policy.controls && tools.length > 0 && !toolPolicies.canEdit && (
          <p className="note">{t("tools.policy.adminOnly")}</p>
        )}

        {tools.length > 0 ? (
          <ToolsTable
            tools={tools}
            consumers={consumers}
            facets={facets}
            policy={policy.controls}
          />
        ) : (
          <EmptyState
            title={t("tools.noneDiscovered")}
            description={t("tools.noneDescription")}
            // A tab inside the connection, not a page of its own: a smaller picture.
            visual={<ToolsScene />}
            visualSize="md"
            action={
              canEdit
                ? { label: t("tools.discover"), onClick: handleRefresh }
                : undefined
            }
          />
        )}
      </div>
    </ContentBlock>
  );
}
