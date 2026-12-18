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

/** Where the agent can be reached, and what starts it on its own. */
export default function AgentTriggersView({
  agentId,
  triggers,
  failed,
}: {
  agentId: string;
  triggers: (EnrichedTrigger & { channel?: boolean })[];
  failed: boolean;
}) {
  const t = useTranslations("AgentsPage.create");
  const channels = triggers.filter((tr) => getTriggerLane(tr) === "channel");
  const automations = triggers.filter((tr) => getTriggerLane(tr) !== "channel");
  return (
    <div className="space-y-6">
      <Section
        icon={MessagesSquare}
        title={t("agentChannels")}
        addHref={`/channels/new?agent=${agentId}`}
        addLabel={t("addTrigger")}
        failed={failed}
        failedText={t("triggersLoadFailed")}
        triggers={channels}
        emptyText={t("noChannels")}
      />
      <Section
        icon={Clock}
        title={t("agentAutomations")}
        addHref={`/triggers/create?agent=${agentId}`}
        addLabel={t("addTrigger")}
        failed={failed}
        failedText={t("triggersLoadFailed")}
        triggers={automations}
        emptyText={t("noTriggers")}
      />
    </div>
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
