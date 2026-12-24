"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { Plus } from "lucide-react";
import { AgentAvatar } from "@/components/AgentAvatar";
import { Button } from "@/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { useCatalogFetchError } from "@/hooks/useCatalogFetchError";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { formatApiError } from "@/lib/api-errors";
import {
  addCatalogSkillToAgentAction,
  addSkillToAgentAction,
  type AgentLite,
} from "../../../bundles/components/actions";

/**
 * Gives the skill to one more agent, picked from those without it. A catalog
 * skill is added to the workspace on the way, and its copy's page opens.
 */
export default function GiveSkillButton({
  skillId,
  isCatalog,
  agents,
  onError,
}: {
  skillId: string;
  isCatalog: boolean;
  /** The agents that do not have it yet. */
  agents: AgentLite[];
  onError: (message: string | null) => void;
}) {
  const t = useTranslations("SkillsPage.overview");
  const router = useWorkspaceRouter();
  const catalogFetchError = useCatalogFetchError();
  const [open, setOpen] = useState(false);
  const [pending, startTransition] = useTransition();

  function give(agent: AgentLite) {
    setOpen(false);
    onError(null);
    startTransition(async () => {
      const failed = t("giveFailed", { agent: agent.name });
      try {
        const result = await (isCatalog
          ? addCatalogSkillToAgentAction(skillId, agent.id)
          : addSkillToAgentAction(skillId, agent.id));
        if (!result.data) {
          onError(catalogFetchError(result, failed));
          return;
        }
        if (result.data !== skillId) router.replace(`/skills/${result.data}`);
        else router.refresh();
      } catch (err) {
        console.error("Failed to give a skill to an agent", err);
        onError(`${failed}: ${formatApiError(err)}`);
      }
    });
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button size="xs" isLoading={pending} disabled={pending}>
          <Plus />
          {t("give")}
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-64 p-0">
        <Command>
          <CommandInput placeholder={t("searchAgents")} />
          <CommandList>
            <CommandEmpty>{t("allHaveIt")}</CommandEmpty>
            <CommandGroup>
              {agents.map((agent) => (
                <CommandItem
                  key={agent.id}
                  value={`${agent.name} ${agent.id}`}
                  onSelect={() => give(agent)}
                >
                  <AgentAvatar agent={agent} size="xs" />
                  <span className="ml-2 truncate">{agent.name}</span>
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
