import React, { useState } from "react";
import { useTranslations } from "next-intl";
import {
  Activity,
  FolderOpen,
  Globe,
  ImageIcon,
  KeyRound,
  Settings,
  Terminal,
  Wrench,
  type LucideIcon,
} from "lucide-react";
import type { Control, UseFormSetValue } from "react-hook-form";
import SearchInput from "@/components/SearchInput/SearchInput";
import SubheaderToolbar from "@/components/SubheaderToolbar";
import { Checkbox } from "@/components/ui/checkbox";
import { CountSegmentedControl } from "@/components/ui/count-segmented-control";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import { Switch } from "@/components/ui/switch";
import { deterministicHue } from "@/lib/avatar-hue";
import type { AgentFormValues, BuiltinToolConfig } from "../types";
import { FILES_TOOLSET } from "../utils/toolFiles";
import {
  hasMethod,
  isCustomSet,
  pickedCount,
  searchPacks,
  withMethod,
  withToolsets,
  type FoundPack,
  type ToolPack,
} from "../utils/toolPacks";
import { useToolLabels } from "../utils/useToolLabels";
import {
  CodeToolModelSettings,
  hasCodeToolModelSettings,
} from "./CodeToolModelSettings";
import { SelectedItemRow } from "./SelectedItemRow";
import { ToolFiles } from "./ToolFiles";

const PACK_ICONS: Record<ToolPack["id"], LucideIcon> = {
  sandbox: Terminal,
  web: Globe,
  library: FolderOpen,
  media: ImageIcon,
  tasks: Activity,
  platform: Settings,
  access: KeyRound,
  other: Wrench,
};

type ToolPacksProps = {
  packs: ToolPack[];
  selected: BuiltinToolConfig[];
  onChange: (tools: BuiltinToolConfig[]) => void;
  control: Control<AgentFormValues>;
  setValue: UseFormSetValue<AgentFormValues>;
};

function PackAvatar({ id }: { id: ToolPack["id"] }) {
  const Icon = PACK_ICONS[id];
  return (
    <EntityAvatar
      hue={deterministicHue(id)}
      size={24}
      iconScale={0.45}
      icon={<Icon strokeWidth={1.85} />}
      aria-hidden
    />
  );
}

/** What a pack's toolsets need set, asked for as soon as one is on. */
function PackSettings({
  pack,
  selected,
  control,
  setValue,
}: Pick<ToolPacksProps, "selected" | "control" | "setValue"> & {
  pack: ToolPack;
}) {
  return pack.toolsets.map(({ name }) => {
    const index = selected.findIndex((entry) => entry.tool_name === name);
    if (index === -1) return null;
    const settings = hasCodeToolModelSettings(name) ? (
      <CodeToolModelSettings
        toolName={name}
        index={index}
        control={control}
        setValue={setValue}
      />
    ) : name === FILES_TOOLSET ? (
      <ToolFiles
        index={index}
        value={selected[index].files}
        setValue={setValue}
      />
    ) : null;
    if (!settings) return null;
    return (
      <div
        key={name}
        className="border-b pb-4 pl-12 pr-3 pt-2 last:border-b-0 dark:border-border"
      >
        {settings}
      </div>
    );
  });
}

/** A toolset's tools as ticks; under its own tick where the pack has several. */
function ToolsetTicks({
  toolset,
  methods,
  headed,
  selected,
  onChange,
}: FoundPack["toolsets"][number] &
  Pick<ToolPacksProps, "selected" | "onChange"> & { headed: boolean }) {
  const labels = useToolLabels();
  const { picked, total } = pickedCount(selected, [toolset]);
  const id = (method: string) => `tool-${toolset.name}-${method}`;
  const descriptions = new Map(
    toolset.available_methods?.map((m) => [m.name, m.description])
  );
  return (
    <div className="space-y-1">
      {headed && (
        <div className="flex items-center gap-2">
          <Checkbox
            id={id("")}
            checked={picked === total}
            indeterminate={picked > 0 && picked < total}
            // A search that hides some of the tools must not tick them.
            disabled={methods.length < total}
            onCheckedChange={(on) =>
              onChange(withToolsets(selected, [toolset], on === true))
            }
          />
          <label
            htmlFor={id("")}
            className="cursor-pointer text-caption font-medium"
          >
            {labels.toolset(toolset)}
          </label>
        </div>
      )}
      <div
        className={
          headed
            ? "grid gap-x-4 pl-6 sm:grid-cols-2"
            : "grid gap-x-4 sm:grid-cols-2"
        }
      >
        {methods.map((method) => (
          <div key={method} className="flex min-w-0 items-center gap-2 py-1">
            <Checkbox
              id={id(method)}
              checked={hasMethod(selected, toolset, method)}
              onCheckedChange={(on) =>
                onChange(withMethod(selected, toolset, method, on === true))
              }
            />
            <label
              htmlFor={id(method)}
              title={descriptions.get(method)}
              className="min-w-0 cursor-pointer truncate text-caption text-foreground"
            >
              {labels.method(toolset, method)}
            </label>
          </div>
        ))}
      </div>
    </div>
  );
}

/**
 * The platform's own tools: whole packs behind a switch each, or the agent's
 * own set, where the same packs open to single tools. Both edit one selection,
 * so a set started from the packs is there to be trimmed.
 */
export function ToolPacks({
  packs,
  selected,
  onChange,
  control,
  setValue,
}: ToolPacksProps) {
  const t = useTranslations("AgentsPage.create.toolPacks");
  const labels = useToolLabels();
  const [mode, setMode] = useState<"packs" | "custom">(() =>
    isCustomSet(selected, packs) ? "custom" : "packs"
  );
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState<ToolPack["id"][]>([]);
  const searching = mode === "custom" && query.trim() !== "";
  const found = searchPacks(packs, searching ? query : "", labels);

  const count = (pack: ToolPack) => {
    const { picked, total } = pickedCount(selected, pack.toolsets);
    const shown = mode === "custom" ? picked > 0 : picked > 0 && picked < total;
    return shown ? (
      <span className="shrink-0 text-caption tabular-nums text-muted-foreground">
        {t("count", { picked, total })}
      </span>
    ) : null;
  };

  return (
    <div className="overflow-hidden rounded-md border dark:border-border">
      <div
        className="flex h-[42px] items-center border-b px-2 dark:border-border"
        // The search sits inside the agent's form: Enter must not save it.
        onKeyDown={(event) => {
          if (event.key === "Enter" && event.target instanceof HTMLInputElement)
            event.preventDefault();
        }}
      >
        <SubheaderToolbar
          categories={
            <CountSegmentedControl
              layoutId="tool-packs-mode"
              value={mode}
              onChange={(next) => {
                setMode(next);
                setQuery("");
              }}
              items={[
                { value: "packs", label: t("modePacks") },
                { value: "custom", label: t("modeCustom") },
              ]}
            />
          }
          search={
            mode === "custom" ? (
              <SearchInput
                delay={150}
                onDebouncedChange={setQuery}
                placeholder={t("search")}
              />
            ) : undefined
          }
        />
      </div>
      {found.length === 0 && (
        <p className="px-3 py-2 text-caption text-muted-foreground">
          {t("nothingFound")}
        </p>
      )}
      {found.map(({ pack, toolsets }) => (
        <React.Fragment key={pack.id}>
          {mode === "packs" ? (
            <SelectedItemRow
              avatar={<PackAvatar id={pack.id} />}
              title={
                <label
                  htmlFor={`tool-pack-${pack.id}`}
                  className="cursor-pointer"
                >
                  {labels.pack(pack.id)}
                </label>
              }
              badge={count(pack)}
              subtitle={labels.packDescription(pack.id)}
              end={
                <Switch
                  id={`tool-pack-${pack.id}`}
                  checked={pickedCount(selected, pack.toolsets).picked > 0}
                  onCheckedChange={(on) =>
                    onChange(withToolsets(selected, pack.toolsets, on))
                  }
                />
              }
            />
          ) : (
            <SelectedItemRow
              avatar={<PackAvatar id={pack.id} />}
              title={labels.pack(pack.id)}
              badge={count(pack)}
              subtitle={labels.packDescription(pack.id)}
              open={searching || open.includes(pack.id)}
              onOpenChange={(next) =>
                setOpen((ids) =>
                  next
                    ? [...ids, pack.id]
                    : ids.filter((other) => other !== pack.id)
                )
              }
            >
              {toolsets.map(({ toolset, methods }) => (
                <ToolsetTicks
                  key={toolset.name}
                  toolset={toolset}
                  methods={methods}
                  headed={pack.toolsets.length > 1}
                  selected={selected}
                  onChange={onChange}
                />
              ))}
            </SelectedItemRow>
          )}
          <PackSettings
            pack={pack}
            selected={selected}
            control={control}
            setValue={setValue}
          />
        </React.Fragment>
      ))}
    </div>
  );
}
