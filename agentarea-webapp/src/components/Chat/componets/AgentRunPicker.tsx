import { useState } from "react";
import { useTranslations } from "next-intl";
import { Check, ChevronDown } from "lucide-react";
import { getHarnessAgentAction } from "@/components/actions";
import { AgentAvatar } from "@/components/AgentAvatar";
import { HarnessIcon, harnessOf } from "@/components/harnesses";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { GroupedSelectPanel } from "@/components/ui/grouped-select";
import { ProviderIcon } from "@/components/ui/provider-icon";
import { useProviderModelGroups } from "@/components/ui/provider-model-selector";
import { SegmentedControl } from "@/components/ui/segmented-control";
import {
  runsOn,
  type PlatformModel,
  type Runner,
  type RunOptions,
} from "@/lib/run-targets";
import { cn } from "@/lib/utils";
import type { Agent } from "../FullChat";

interface AgentRunPickerProps {
  agent: Agent;
  agents?: Agent[];
  onAgentChange?: (agent: Agent) => void;
  runOptions?: RunOptions | null;
  disabled?: boolean;
}

/** Where a row runs: a platform model with its provider's mark, or a harness. */
type Where = {
  label: string;
  icon?: React.ReactNode;
  /** Shown after the label, e.g. that the harness is offline. */
  note?: string | null;
};

/** The line under a row's name: the model or harness it runs on. */
function WhereLine({ where }: { where: Where }) {
  return (
    <span
      className="flex min-w-0 items-center gap-1.5 text-[12px] leading-4 text-zinc-500 dark:text-zinc-400"
      title={where.label}
    >
      {where.icon}
      <span className="truncate">{where.label}</span>
      {where.note ? <span className="shrink-0">· {where.note}</span> : null}
    </span>
  );
}

function Row({
  icon,
  name,
  where,
  selected,
}: {
  icon: React.ReactNode;
  name: string;
  where: Where | null;
  selected: boolean;
}) {
  return (
    <span className="flex w-full min-w-0 items-center gap-2.5">
      <span className="flex w-6 shrink-0 justify-center">{icon}</span>
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="truncate leading-5" title={name}>
          {name}
        </span>
        {where ? <WhereLine where={where} /> : null}
      </span>
      <Check
        className={cn(
          "h-3.5 w-3.5 shrink-0",
          selected ? "opacity-100" : "opacity-0"
        )}
      />
    </span>
  );
}

type Tab = "agents" | "models" | "harnesses";

function ModelMark({
  model,
  className,
}: {
  model: PlatformModel;
  className: string;
}) {
  return (
    <ProviderIcon
      iconUrl={model.iconUrl}
      name={model.provider ?? model.name}
      size="sm"
      className={cn("shrink-0", className)}
    />
  );
}

/**
 * Who takes the task: an agent, which runs where it is set up to, or a harness
 * (a Codex or Claude Code CLI) given the task directly with no agent configured.
 */
export function AgentRunPicker({
  agent,
  agents,
  onAgentChange,
  runOptions,
  disabled,
}: AgentRunPickerProps) {
  const t = useTranslations("Chat.inputControls");
  const [error, setError] = useState<string | null>(null);
  const tabOf = (a: Agent): Tab =>
    a.harnessClientId ? "harnesses" : a.modelOverrideId ? "models" : "agents";
  const [tab, setTab] = useState<Tab>(() => tabOf(agent));
  const [open, setOpen] = useState(false);
  const tModels = useTranslations("ModelSelector");
  const canSwitch = Boolean(onAgentChange);
  const harnesses = canSwitch ? (runOptions?.runners ?? []) : [];

  const runnerWhere = (runner: Runner): Where => ({
    label: runner.default_model ?? harnessOf(runner.kind).label,
    icon: <HarnessIcon kind={runner.kind} className="h-3.5 w-3.5 shrink-0" />,
    note: runner.online ? null : t("runnerOffline"),
  });

  const whereOf = (candidate: Agent): Where | null => {
    if (!runOptions) return null;
    const where = runsOn(
      { modelId: candidate.modelId ?? null, client: candidate.client ?? null },
      runOptions
    );
    if (!where) return null;
    if (where.on === "runner") return runnerWhere(where.runner);
    return {
      label: where.model.name,
      icon: <ModelMark model={where.model} className="h-3.5 w-3.5" />,
    };
  };

  // A model is run by the workspace's AgentArea agent with the model swapped in.
  const platformAgent = agents?.find((candidate) => candidate.isPlatform);
  const models = canSwitch && platformAgent ? (runOptions?.models ?? []) : [];
  const modelGroups = useProviderModelGroups(
    models.map((model) => model.instance)
  );
  const pickModel = (id: string) => {
    const model = models.find((candidate) => candidate.id === id);
    setOpen(false);
    if (!platformAgent || !model) return;
    onAgentChange?.({
      ...platformAgent,
      modelId: model.id,
      modelOverrideId: model.id,
    });
  };

  const tabs = (
    [
      { value: "agents", label: t("agents"), shown: Boolean(agents?.length) },
      { value: "models", label: t("models"), shown: models.length > 0 },
      {
        value: "harnesses",
        label: t("harnesses"),
        shown: harnesses.length > 0,
      },
    ] as const
  ).filter((item) => item.shown);
  const shownTab = tabs.some((item) => item.value === tab)
    ? tab
    : (tabs[0]?.value ?? "agents");

  const current = whereOf(agent);

  const pickHarness = async (runner: Runner) => {
    setError(null);
    const result = await getHarnessAgentAction(runner.id);
    if (result.ok) onAgentChange?.(result.agent);
    else setError(result.error);
  };

  const itemClass =
    "min-h-8 rounded-sm px-2 py-1.5 text-[13px] font-normal text-zinc-800 focus:bg-zinc-100/90 dark:text-zinc-100 dark:focus:bg-zinc-900";
  const harnessKind = agent.harnessClientId ? agent.client?.kind : null;

  return (
    <DropdownMenu open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger
        disabled={disabled || !canSwitch}
        aria-label={t("agent")}
        title={error ?? undefined}
        className={cn(
          "group flex h-7 w-fit min-w-0 max-w-full items-center gap-1.5 rounded-md border border-transparent bg-transparent pl-1.5 pr-1.5 text-left outline-none",
          "transition-colors duration-150 ease-out hover:bg-zinc-100/70 data-[state=open]:bg-zinc-100/80 disabled:cursor-default disabled:hover:bg-transparent",
          "dark:hover:bg-zinc-800/80 dark:data-[state=open]:bg-zinc-800/80"
        )}
      >
        {agent.modelOverrideId && current ? (
          <>
            {current.icon}
            <span className="min-w-0 max-w-[16rem] truncate pb-px text-[13px] leading-[1.2] text-zinc-700 dark:text-zinc-200">
              {current.label}
            </span>
          </>
        ) : (
          <>
            {harnessKind ? (
              <HarnessIcon kind={harnessKind} className="h-4 w-4 shrink-0" />
            ) : (
              <AgentAvatar agent={agent} size="xs" className="shrink-0" />
            )}
            <span
              className={cn(
                "min-w-0 max-w-[12rem] truncate pb-px text-[13px] leading-[1.2] text-zinc-700 dark:text-zinc-200",
                error && "text-destructive"
              )}
            >
              {agent.name}
            </span>
          </>
        )}
        {current && !agent.modelOverrideId ? (
          <span className="flex min-w-0 max-w-[16rem] items-center gap-1.5 pb-px text-[13px] leading-[1.2] text-zinc-500 dark:text-zinc-400">
            {current.icon}
            <span className="truncate">{current.label}</span>
          </span>
        ) : null}
        {canSwitch ? (
          <ChevronDown className="h-3.5 w-3.5 shrink-0 text-zinc-400 dark:text-zinc-500" />
        ) : null}
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="start"
        onCloseAutoFocus={() => setTab(tabOf(agent))}
        sideOffset={8}
        className={cn(
          "max-h-[min(28rem,var(--radix-dropdown-menu-content-available-height))] w-[min(28rem,calc(100vw-2rem))] overflow-y-auto rounded-md border border-zinc-200/90 bg-white p-1 text-zinc-900",
          "shadow-[0_12px_32px_rgba(15,23,42,0.10),0_2px_6px_rgba(15,23,42,0.04)]",
          "dark:border-zinc-800 dark:bg-zinc-950/95 dark:text-zinc-100"
        )}
      >
        {tabs.length > 1 ? (
          <div className="sticky top-0 z-10 -mx-1 -mt-1 mb-1 bg-white px-1 pb-1 pt-1 dark:bg-zinc-950">
            <SegmentedControl<Tab>
              layoutId="agent-run-picker-tab"
              value={shownTab}
              onChange={setTab}
              items={tabs.map(({ value, label }) => ({ value, label }))}
              className="flex w-full"
              itemClassName="min-w-0 flex-1"
            />
          </div>
        ) : null}
        {shownTab === "agents"
          ? agents?.map((candidate) => (
              <DropdownMenuItem
                key={candidate.id}
                className={itemClass}
                onSelect={() => onAgentChange?.(candidate)}
              >
                <Row
                  icon={
                    <AgentAvatar
                      agent={candidate}
                      size="sm"
                      className="shrink-0"
                    />
                  }
                  name={candidate.name}
                  where={whereOf(candidate)}
                  selected={candidate.id === agent.id && !agent.modelOverrideId}
                />
              </DropdownMenuItem>
            ))
          : null}
        {shownTab === "models" ? (
          // The model selector's own panel, so a model is picked here as it is
          // on an agent. Its search keeps its keys from the menu's typeahead.
          <div
            className="-mx-1 -mb-1 border-t border-zinc-200/80 dark:border-zinc-800"
            onKeyDown={(event) => {
              if (event.key !== "Escape") event.stopPropagation();
            }}
          >
            <GroupedSelectPanel
              groups={modelGroups}
              value={agent.modelOverrideId ?? undefined}
              onSelect={pickModel}
              groupsTitle={tModels("configurations")}
              itemsTitle={tModels("models")}
              searchPlaceholder={tModels("search")}
              noResults={tModels("noModels")}
              emptyMessage={tModels("noModels")}
            />
          </div>
        ) : null}
        {shownTab === "harnesses"
          ? harnesses.map((runner) => (
              <DropdownMenuItem
                key={runner.id}
                className={itemClass}
                onSelect={() => void pickHarness(runner)}
              >
                <Row
                  icon={
                    <HarnessIcon
                      kind={runner.kind}
                      className="h-5 w-5 shrink-0"
                    />
                  }
                  name={runner.name}
                  where={runnerWhere(runner)}
                  selected={agent.harnessClientId === runner.id}
                />
              </DropdownMenuItem>
            ))
          : null}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
