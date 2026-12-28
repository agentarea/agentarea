"use client";

import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { Sparkles } from "lucide-react";
import { ClaudeIcon } from "@/components/brand-icons";
import { SectionCard, SoftTile } from "@/components/Overview/OverviewCard";
import { Button } from "@/components/ui/button";
import { CopyableText } from "@/components/ui/copyable-text";
import { StatusIndicator } from "@/components/ui/status-indicator";
import Link from "@/components/WorkspaceLink";
import { ENTITY_ICONS } from "@/lib/entity-icons";
import { useClientApiUrl } from "@/lib/use-client-api-url";
import { ChatWelcome } from "./componets/ChatWelcome";

const ConnectionIcon = ENTITY_ICONS.mcp;
const AgentIcon = ENTITY_ICONS.agent;

/**
 * The workplace of someone with no plan and no agent on a model of their own: a
 * task sent from here could not run, so in place of the composer stand the
 * things that work at once.
 */
export function WorkplaceStart({
  connectionCount,
  hasOwnModel,
}: {
  connectionCount: number;
  /** A model of the workspace's own is there, with no agent on it yet. */
  hasOwnModel: boolean;
}) {
  const t = useTranslations("WorkplacePage.start");
  const apiUrl = useClientApiUrl();

  return (
    <div className="mx-auto flex h-full w-full max-w-3xl flex-col justify-center gap-8 overflow-y-auto py-8">
      <div className="flex w-full flex-none items-center justify-center">
        <ChatWelcome icon={Sparkles} title={t("title")} />
      </div>
      <div className="flex-none px-4 md:px-6">
        <SectionCard>
          <StartRow
            icon={<ConnectionIcon />}
            title={t("connect")}
            hint={
              connectionCount > 0 ? (
                <StatusIndicator kind="done" size="sm">
                  {t("connected", { count: connectionCount })}
                </StatusIndicator>
              ) : (
                t("connectHint")
              )
            }
            action={
              <Button
                asChild
                size="sm"
                variant={connectionCount > 0 ? "outline" : "default"}
              >
                <Link href="/connections">
                  {t(connectionCount > 0 ? "connectMore" : "connectAction")}
                </Link>
              </Button>
            }
          />
          <StartRow
            icon={<ClaudeIcon />}
            title={t("chat")}
            hint={t("chatHint")}
          >
            <CopyableText
              text={`${apiUrl.replace(/\/+$/, "")}/mcp?toolsets=default`}
              className="mt-2.5"
            />
          </StartRow>
          <StartRow
            icon={<AgentIcon />}
            title={t("model")}
            hint={t(hasOwnModel ? "agentHint" : "modelHint")}
            action={
              <Button asChild size="sm" variant="outline">
                <Link href={hasOwnModel ? "/agents/create" : "/models"}>
                  {t(hasOwnModel ? "agentAction" : "modelAction")}
                </Link>
              </Button>
            }
          />
        </SectionCard>
      </div>
    </div>
  );
}

function StartRow({
  icon,
  title,
  hint,
  action,
  children,
}: {
  icon: ReactNode;
  title: string;
  hint: ReactNode;
  action?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <div className="flex items-start gap-3 border-b border-border/60 px-4 py-3.5 last:border-b-0">
      <SoftTile icon={icon} />
      <div className="min-w-0 flex-1">
        <div className="text-body font-medium">{title}</div>
        <div className="mt-0.5 text-caption text-muted-foreground">{hint}</div>
        {children}
      </div>
      {action ? <div className="shrink-0 self-center">{action}</div> : null}
    </div>
  );
}
