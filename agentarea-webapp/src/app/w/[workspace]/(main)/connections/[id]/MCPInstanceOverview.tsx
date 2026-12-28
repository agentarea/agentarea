"use client";

import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import {
  ExternalLink,
  GitBranch,
  Github,
  Globe,
  TriangleAlert,
} from "lucide-react";
import EntityMark from "@/components/EntityMark";
import FormError from "@/components/FormError";
import {
  CardField,
  EmptyRow,
  FactRow,
  GlanceRow,
  HeroMeta,
  SectionCard,
  SectionCardHead,
  SoftTile,
} from "@/components/Overview/OverviewCard";
import { OverviewHero } from "@/components/Overview/OverviewHero";
import SectionLoadError from "@/components/SectionLoadError";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { CopyableText } from "@/components/ui/copyable-text";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { ENTITY_ICONS } from "@/lib/entity-icons";
import { mcpIdentity } from "@/lib/entity-identity";
import { useClientApiUrl } from "@/lib/use-client-api-url";
import { mcpEventsServers } from "../../events/[streamId]/mcpEventsSource";
import { getMcpConnectionState } from "../state";
import type { Tool } from "../tool-facets";
import { MCPInstance, MCPServer } from "../types";
import {
  getMCPInstanceToolCount,
  TRANSPORT_LABEL,
} from "../utils";
import { verifyInstance } from "./actions";
import ConnectionOverviewBody, {
  LastCallMeta,
  type ConnectionUse,
} from "./ConnectionOverviewBody";

interface Props {
  instance: MCPInstance;
  serverSpec: MCPServer | null;
  memberNames?: Record<string, string>;
  use: ConnectionUse;
  /** Verifying needs edit on the connection; without it there is no button. */
  canEdit: boolean;
}

interface McpServerJsonSpec {
  remotes?: Array<{ url?: string }>;
  repository?: { url?: string; source?: string };
  websiteUrl?: string;
}

const externalLinkClass =
  "font-medium text-muted-foreground underline-offset-2 hover:underline";

export default function MCPInstanceOverview({
  instance,
  serverSpec,
  memberNames = {},
  use,
  canEdit,
}: Props) {
  const t = useTranslations("MCPServersPage.instanceDetail");
  const tState = useTranslations("MCPServersPage.state");
  const tOverview = useTranslations("MCPServersPage.overview");
  const router = useWorkspaceRouter();
  const apiBaseUrl = useClientApiUrl();
  const [verifyError, setVerifyError] = useState<string | null>(null);
  const [isVerifying, setIsVerifying] = useState(false);

  const verification = instance.verification as
    | {
        status: string;
        at?: string | null;
        error?: { message: string; code?: string | null } | null;
      }
    | null
    | undefined;

  // Stuck detection: in_progress verification older than 30s
  const isStuck =
    verification?.status === "in_progress" &&
    verification.at &&
    Date.now() - new Date(verification.at).getTime() > 30_000;

  const handleVerify = async () => {
    setIsVerifying(true);
    setVerifyError(null);
    try {
      const result = await verifyInstance(instance.id);
      if (result.error) {
        setVerifyError(apiErrorMessage(result, t("errors.verifyFailed")));
        return;
      }
      router.refresh();
    } catch (err) {
      console.error("Failed to verify MCP instance", err);
      setVerifyError(`${t("errors.verifyFailed")}: ${formatApiError(err)}`);
    } finally {
      setIsVerifying(false);
    }
  };

  // Poll while verification is in_progress
  useEffect(() => {
    if (verification?.status !== "in_progress") return;
    const interval = setInterval(() => router.refresh(), 2000);
    return () => clearInterval(interval);
  }, [verification?.status, router]);

  const containerImage = instance.json_spec?.image as string | undefined;
  const containerPort = instance.json_spec?.port as number | undefined;
  const toolCount = getMCPInstanceToolCount(instance);

  const isUrlType = instance.transport === "url";
  const isCommandType = instance.transport === "command";
  const isBundleType = instance.transport === "bundle";
  const bundleMembers = (instance.json_spec?.members ?? []) as string[];

  // Command-type fields
  const commandStr = instance.json_spec?.command as string | undefined;
  const commandArgs = (instance.json_spec?.args ?? []) as string[];

  // URL-type fields. The endpoint lives on the parent server spec for catalog
  // instances (remote_url / remotes[].url), not in the instance json_spec —
  // fall back so the connection card isn't empty.
  const endpointUrl = (instance.json_spec?.endpoint_url ||
    serverSpec?.remote_url ||
    (serverSpec?.json_spec as McpServerJsonSpec | undefined)?.remotes?.[0]
      ?.url) as string | undefined;

  // The one way in, for every transport: AgentArea's demand gateway, keyed by
  // instance id. It is what gives on-demand start, the request lease and idle
  // reclamation, so nothing here should ever offer a second, direct address —
  // the workload's own URL is the manager's business.
  const agentareaProxyUrl = `${apiBaseUrl}/v1/mcp/${instance.id}/mcp`;

  const specJson = serverSpec?.json_spec as McpServerJsonSpec | undefined;
  const repoUrl = specJson?.repository?.url;
  const repoSource = specJson?.repository?.source;
  const websiteUrl = specJson?.websiteUrl;
  const displayDescription = instance.description || serverSpec?.description;

  // The same verdict the connections list shows, so the two never disagree.
  const connectionState = getMcpConnectionState({
    verification: instance.verification,
    last_dispatch: instance.last_dispatch,
    toolCount,
  });
  const tools = (instance.tools ??
    instance.json_spec?.available_tools ??
    []) as Tool[];
  const [offered] = mcpEventsServers([instance]);

  return (
    <div className="font-sans md:flex md:h-full md:min-h-0 md:flex-col md:overflow-hidden">
      <OverviewHero
        mark={
          <EntityMark
            identity={mcpIdentity(instance, serverSpec, endpointUrl)}
            className="mt-0.5 h-[34px] w-[34px] shrink-0 rounded-[5px]"
          />
        }
        title={instance.name || t("header.untitled")}
        status={
          <StatusIndicator
            kind={connectionState.kind}
            className="whitespace-nowrap text-control font-medium"
          >
            {tState(connectionState.key)}
          </StatusIndicator>
        }
        description={displayDescription}
        showMoreLabel={t("showMore")}
        showLessLabel={t("showLess")}
        meta={
          <>
            <LastCallMeta lastDispatch={instance.last_dispatch} />
            <HeroMeta icon={<ENTITY_ICONS.mcp />}>
              {TRANSPORT_LABEL[instance.transport]}
            </HeroMeta>
            {serverSpec?.version && (
              <HeroMeta icon={<GitBranch />}>v{serverSpec.version}</HeroMeta>
            )}
            {repoUrl && (
              <HeroMeta icon={repoSource === "github" ? <Github /> : <Globe />}>
                <a
                  href={repoUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className={externalLinkClass}
                >
                  {repoSource === "github"
                    ? t("meta.github")
                    : t("meta.repository")}
                </a>
              </HeroMeta>
            )}
            {websiteUrl && (
              <HeroMeta icon={<ExternalLink />}>
                <a
                  href={websiteUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className={externalLinkClass}
                >
                  {t("meta.website")}
                </a>
              </HeroMeta>
            )}
          </>
        }
      />

      {/* What needs a hand before anything else on the page. */}
      {(isStuck ||
        verifyError ||
        (verification?.status === "failed" && verification.error)) && (
        <div className="mx-4 mt-3 space-y-2 md:shrink-0">
          {verifyError && <FormError>{verifyError}</FormError>}
          {isStuck && (
            <Alert className="flex items-center justify-between gap-3">
              <span className="flex items-center gap-2">
                <TriangleAlert className="h-4 w-4 shrink-0 text-muted-foreground" />
                {t("verify.stuck")}
              </span>
              {canEdit && (
                <Button
                  size="xs"
                  variant="outline"
                  onClick={handleVerify}
                  isLoading={isVerifying}
                  disabled={isVerifying}
                >
                  {t("verify.verify")}
                </Button>
              )}
            </Alert>
          )}
          {verification?.status === "failed" && verification.error && (
            <Alert variant="destructive">
              <TriangleAlert className="h-4 w-4" />
              <AlertTitle>{t("verify.failedTitle")}</AlertTitle>
              <AlertDescription className="space-y-2">
                <p>{verification.error.message}</p>
                {verification.error.code && (
                  <p className="font-mono text-caption opacity-70">
                    {t("verify.code", { code: verification.error.code })}
                  </p>
                )}
                {canEdit && (
                  <Button
                    size="xs"
                    variant="outline"
                    onClick={handleVerify}
                    isLoading={isVerifying}
                    disabled={isVerifying}
                  >
                    {t("verify.retry")}
                  </Button>
                )}
              </AlertDescription>
            </Alert>
          )}
        </div>
      )}

      <ConnectionOverviewBody
        connection={instance}
        state={connectionState}
        tools={tools}
        use={use}
        technical={
          <>
            <CardField label={t("connection.connectUrl")}>
              <CopyableText text={agentareaProxyUrl} />
              <p className="note">{t("connection.connectUrlHint")}</p>
            </CardField>

            {isUrlType && endpointUrl && (
              <CardField label={t("connection.endpoint")}>
                <CopyableText text={endpointUrl} />
              </CardField>
            )}

            {!isCommandType && !isUrlType && containerImage && (
              <CardField label={t("connection.image")}>
                <CopyableText text={containerImage} />
              </CardField>
            )}
            {!isCommandType && !isUrlType && containerPort && (
              <CardField label={t("container.port")}>
                <span className="font-mono text-compact">
                  {containerPort}
                </span>
              </CardField>
            )}

            {isCommandType && commandStr && (
              <CardField label={t("connection.command")}>
                <CopyableText
                  text={`${commandStr} ${commandArgs.join(" ")}`.trim()}
                />
                <p className="note">{t("command.note")}</p>
              </CardField>
            )}
          </>
        }
      >
        {offered && (
          <SectionCard>
            <SectionCardHead
              icon={<ENTITY_ICONS.stream />}
              title={tOverview("events")}
              count={offered.error ? undefined : offered.events.length}
              link={{ label: tOverview("toStreams"), href: "/events" }}
            />
            {offered.error ? (
              <div className="px-[15px] py-3 [&>div]:mb-0">
                <SectionLoadError message={offered.error} />
              </div>
            ) : offered.events.length === 0 ? (
              <EmptyRow text={tOverview("noEvents")} />
            ) : (
              <div className="max-h-80 overflow-y-auto">
                {offered.events.map((event) => (
                  <FactRow
                    key={event.name}
                    title={event.description ?? event.name}
                    sub={<span className="font-mono">{event.name}</span>}
                  />
                ))}
              </div>
            )}
          </SectionCard>
        )}
        {isBundleType && bundleMembers.length > 0 && (
          <SectionCard className="[&>a:last-child>div]:border-b-0">
            <SectionCardHead
              icon={<ENTITY_ICONS.mcp />}
              title={t("bundle.members")}
              count={bundleMembers.length}
            />
            {bundleMembers.map((memberId) => (
              <GlanceRow
                key={memberId}
                href={`/connections/${memberId}`}
                tile={<SoftTile icon={<ENTITY_ICONS.mcp />} />}
                title={memberNames[memberId] || memberId}
                sub={t("bundle.memberSub")}
              />
            ))}
          </SectionCard>
        )}
      </ConnectionOverviewBody>
    </div>
  );
}
