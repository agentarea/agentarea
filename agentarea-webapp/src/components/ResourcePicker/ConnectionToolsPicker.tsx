"use client";

import { useTranslations } from "next-intl";
import { MethodsList } from "@/app/w/[workspace]/(main)/agents/create/components/MethodsList";
import { Switch } from "@/components/ui/switch";

/**
 * Which tools (MCP) or operations (API) of an attached connection a task may
 * call: all of them, later ones included, or a ticked list.
 */
export function ConnectionToolsPicker({
  id,
  tools,
  allowed,
  onChange,
  onDetach,
}: {
  id: string;
  tools: { name: string; description?: string }[];
  /** null: every tool. */
  allowed: string[] | null;
  onChange: (allowed: string[] | null) => void;
  /** A connection without a single tool is not attached. */
  onDetach: () => void;
}) {
  const t = useTranslations("AgentsPage");
  const tMethods = useTranslations("MethodsList");
  const names = tools.map((tool) => tool.name);
  const enabled = (name: string) => allowed === null || allowed.includes(name);
  const set = (next: string[]) => (next.length ? onChange(next) : onDetach());

  return (
    <div className="space-y-2">
      <div className="flex items-center gap-2">
        <Switch
          id={`${id}-all-tools`}
          size="xs"
          checked={allowed === null}
          onCheckedChange={(all) => onChange(all ? null : names)}
        />
        <label
          htmlFor={`${id}-all-tools`}
          className="cursor-pointer text-caption text-foreground"
        >
          {t("create.allToolsIncludingNew")}
        </label>
      </div>
      <MethodsList
        wide
        methods={tools}
        selectedMethods={Object.fromEntries(
          names.map((name) => [name, enabled(name)])
        )}
        onMethodToggle={(name, checked) =>
          set(names.filter((n) => (n === name ? checked : enabled(n))))
        }
        toolName={id}
        label={tMethods("availableTools", {
          enabled: names.filter(enabled).length,
          total: names.length,
        })}
      />
    </div>
  );
}
