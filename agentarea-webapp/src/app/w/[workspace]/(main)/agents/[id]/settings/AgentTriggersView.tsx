"use client";

import { useTranslations } from "next-intl";
import { Clock, MessagesSquare, Plus, type LucideIcon } from "lucide-react";
import FormLabel from "@/components/FormLabel/FormLabel";
import { Button } from "@/components/ui/button";
import Link from "@/components/WorkspaceLink";
import {
  getTriggerLane,
  type EnrichedTrigger,
} from "../../../triggers/components/triggerDisplay";
import TriggersTable from "../../../triggers/components/TriggersTable";

/**
 * Where the agent can be reached (channels), or what starts it on its own
 * (schedules and automations).
 */
export default function AgentTriggersView({
  agentId,
  lane,
  triggers,
  failed,
}: {
  agentId: string;
  lane: "channel" | "automation";
  triggers: (EnrichedTrigger & { channel?: boolean })[];
  failed: boolean;
}) {
  const t = useTranslations("AgentsPage.create");
  const shown = triggers.filter(
    (tr) => (getTriggerLane(tr) === "channel") === (lane === "channel")
  );
  return lane === "channel" ? (
    <Section
      icon={MessagesSquare}
      title={t("agentChannels")}
      addHref={`/channels/new?agent=${agentId}`}
      addLabel={t("addTrigger")}
      failed={failed}
      failedText={t("triggersLoadFailed")}
      triggers={shown}
      emptyText={t("noChannels")}
    />
  ) : (
    <Section
      icon={Clock}
      title={t("agentAutomations")}
      addHref={`/triggers/create?agent=${agentId}`}
      addLabel={t("addTrigger")}
      failed={failed}
      failedText={t("triggersLoadFailed")}
      triggers={shown}
      emptyText={t("noTriggers")}
    />
  );
}

function Section({
  icon,
  title,
  addHref,
  addLabel,
  failed,
  failedText,
  triggers,
  emptyText,
}: {
  icon: LucideIcon;
  title: string;
  addHref: string;
  addLabel: string;
  failed: boolean;
  failedText: string;
  triggers: EnrichedTrigger[];
  emptyText: string;
}) {
  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-2">
        <FormLabel icon={icon}>{title}</FormLabel>
        <Button asChild size="xs" variant="outline">
          <Link href={addHref}>
            <Plus />
            {addLabel}
          </Link>
        </Button>
      </div>
      {failed ? (
        <p className="text-caption text-destructive">{failedText}</p>
      ) : triggers.length > 0 ? (
        <TriggersTable triggers={triggers} hideAgentColumn />
      ) : (
        <p className="text-caption text-muted-foreground">{emptyText}</p>
      )}
    </div>
  );
}
