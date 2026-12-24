"use client";

import type { ReactNode } from "react";
import { useLocale, useNow, useTranslations } from "next-intl";
import {
  Activity,
  ChevronRight,
  Lock,
  Terminal,
  TriangleAlert,
  Users,
  Wrench,
} from "lucide-react";
import { AgentAvatar } from "@/components/AgentAvatar";
import {
  CardField,
  EmptyRow,
  FactRow,
  GlanceRow,
  HeroMeta,
  SectionCard,
  SectionCardHead,
} from "@/components/Overview/OverviewCard";
import SectionLoadError from "@/components/SectionLoadError";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { CopyableText } from "@/components/ui/copyable-text";
import Link from "@/components/WorkspaceLink";
import type { MCPInstanceConsumer } from "@/lib/api";
import { relativeParts } from "../relative-parts";
import type { ConnectionState } from "../state";
import type { ToolPoliciesResult } from "../toolPolicyData";
import { readLastDispatch } from "../usage";

/** Tools named on the overview; the Tools tab has them all. */
const SHOWN_TOOLS = 6;

/** Who has a connection and what its tools may do, read once for either kind. */
export interface ConnectionUse {
  consumers: MCPInstanceConsumer[] | null;
  consumersError: string | null;
  toolPolicies: ToolPoliciesResult;
}

/** When an agent last called through the connection, beside its name. */
export function LastCallMeta({ lastDispatch }: { lastDispatch: unknown }) {
  const t = useTranslations("MCPServersPage.overview");
  const tState = useTranslations("MCPServersPage.state");
  const locale = useLocale();
  const now = useNow({ updateInterval: 60_000 });
  const at = relativeParts(readLastDispatch(lastDispatch)?.at, now, locale);
  return (
    <HeroMeta icon={<Activity />}>
      <span suppressHydrationWarning>
        {at
          ? t("lastCall", { when: `${at.value} ${at.unit ?? ""}`.trim() })
          : tState("neverCalled")}
      </span>
    </HeroMeta>
  );
}

/**
 * What a connection's overview says under its hero, for either kind: what it
 * can do, who has it and who may use it. Addresses and ids are
 * for wiring another client up, so they wait folded at the end; headers and
 * query parameters are on Settings alone.
 */
export default function ConnectionOverviewBody({
  connection,
  state,
  tools,
  use,
  technical,
  children,
}: {
  connection: {
    id: string;
    personal?: boolean;
    is_owner?: boolean;
    managed_by?: string | null;
  };
  state: ConnectionState;
  tools: { name: string; description?: string | null }[];
  use: ConnectionUse;
  /** The kind's own addresses, as `CardField`s. */
  technical: ReactNode;
  /** A section only this kind has, after who uses it. */
  children?: ReactNode;
}) {
  const t = useTranslations("MCPServersPage.overview");
  const tDetail = useTranslations("MCPServersPage.instanceDetail");
  const tSharing = useTranslations("MCPServersPage.sharing");
  const { consumers, consumersError, toolPolicies } = use;
  const base = `/connections/${connection.id}`;

  const policyOf = (name: string) => toolPolicies.policies?.[name]?.effective;
  const denied = tools.filter((tool) => policyOf(tool.name) === "deny").length;
  const asking = tools.filter(
    (tool) => policyOf(tool.name) === "approval"
  ).length;
  const limits = [
    asking > 0 && t("asking", { count: asking }),
    denied > 0 && t("denied", { count: denied }),
  ].filter(Boolean);

  const access = connection.managed_by
    ? t("accessManaged")
    : !connection.personal
      ? tSharing("shared")
      : connection.is_owner
        ? tSharing("personalOwn")
        : tSharing("personalOther");

  return (
    <div className="w-full bg-background px-4 pb-11 pt-[18px] md:min-h-0 md:flex-1 md:overflow-y-auto md:overscroll-contain">
      {state.key === "failing" && state.error && (
        <Alert variant="destructive" className="mb-4">
          <TriangleAlert className="h-4 w-4" />
          <AlertTitle>{t("lastCallFailed")}</AlertTitle>
          <AlertDescription className="space-y-2">
            <p className="break-words">{state.error}</p>
            <Button asChild size="xs" variant="outline">
              <Link href={`${base}/settings`}>{t("openSettings")}</Link>
            </Button>
          </AlertDescription>
        </Alert>
      )}

      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
        <SectionCard>
          <SectionCardHead
            icon={<Wrench />}
            title={t("canDo")}
            count={tools.length}
            link={{ label: t("allTools"), href: `${base}/tools` }}
          />
          {tools.length === 0 ? (
            <EmptyRow text={tDetail("tools.noneDiscovered")} />
          ) : (
            tools.slice(0, SHOWN_TOOLS).map((tool) => {
              const policy = policyOf(tool.name);
              return (
                <FactRow
                  key={tool.name}
                  title={tool.description?.trim() || tool.name}
                  sub={<span className="font-mono">{tool.name}</span>}
                  trailing={
                    policy === "deny"
                      ? t("toolDenied")
                      : policy === "approval"
                        ? t("toolAsks")
                        : undefined
                  }
                />
              );
            })
          )}
          {tools.length > 0 && (
            <p className="border-t border-border/60 px-[15px] py-3 text-caption text-muted-foreground">
              {!toolPolicies.policies
                ? toolPolicies.error
                : limits.length > 0
                  ? limits.join(" · ")
                  : t("allAllowed")}
            </p>
          )}
        </SectionCard>

        <div className="flex min-w-0 flex-col gap-4">
          <SectionCard className="[&>a:last-child>div]:border-b-0">
            <SectionCardHead
              icon={<Users />}
              title={tDetail("consumers.heading")}
              count={consumers?.length}
            />
            {consumersError ? (
              <div className="px-[15px] py-3 [&>div]:mb-0">
                <SectionLoadError message={consumersError} />
              </div>
            ) : !consumers || consumers.length === 0 ? (
              <EmptyRow
                text={tDetail("consumers.empty")}
                action={{ label: t("toAgents"), href: "/agents" }}
              />
            ) : (
              consumers.map((consumer) => (
                <GlanceRow
                  key={consumer.agent_id}
                  href={`/agents/${consumer.agent_slug ?? consumer.agent_id}`}
                  tile={
                    <AgentAvatar
                      agent={{
                        id: consumer.agent_id,
                        name: consumer.agent_name,
                      }}
                      size="xs"
                    />
                  }
                  title={consumer.agent_name}
                  sub={
                    consumer.enabled_tools == null
                      ? tDetail("consumers.allTools")
                      : tDetail("consumers.toolCount", {
                          count: consumer.enabled_tools.length,
                        })
                  }
                />
              ))
            )}
          </SectionCard>

          {children}

          <SectionCard>
            <SectionCardHead
              icon={connection.personal ? <Lock /> : <Users />}
              title={tSharing("title")}
              link={
                connection.managed_by
                  ? undefined
                  : { label: t("changeAccess"), href: `${base}/access` }
              }
            />
            <p className="px-[15px] py-3 text-compact">{access}</p>
          </SectionCard>

          <SectionCard>
            <Collapsible>
              <CollapsibleTrigger className="group flex w-full items-center gap-[9px] px-[15px] py-[11px] text-left text-compact font-semibold hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring">
                <Terminal className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                <span className="flex-1">{t("technical")}</span>
                <ChevronRight className="h-3.5 w-3.5 text-muted-foreground transition-transform group-data-[state=open]:rotate-90" />
              </CollapsibleTrigger>
              <CollapsibleContent className="aa-collapsible">
                <div className="border-t border-border/60">
                  {technical}
                  <CardField label={tDetail("details.id")}>
                    <CopyableText text={connection.id} />
                  </CardField>
                </div>
              </CollapsibleContent>
            </Collapsible>
          </SectionCard>
        </div>
      </div>
    </div>
  );
}
