import { useTranslations } from "next-intl";
import { getBuiltinToolLabel } from "./builtinToolUtils";
import type { ToolPack, Toolset } from "./toolPacks";

/**
 * Names of packs, toolsets and their tools in the reader's language. The API
 * names every toolset and tool in English; a locale only adds its own words
 * under `toolNames`, so a tool nobody translated yet still has a name.
 */
export function useToolLabels() {
  const t = useTranslations("AgentsPage.create.toolPacks");
  const names = useTranslations("AgentsPage.create.toolNames");
  const keyOf = (toolset: Toolset) => toolset.name.replace(/^agentarea\//, "");
  const translated = (key: string) => (names.has(key) ? names(key) : null);

  return {
    pack: (id: ToolPack["id"]) => t(`${id}.label`),
    packDescription: (id: ToolPack["id"]) => t(`${id}.description`),
    toolset: (toolset: Toolset) =>
      translated(`${keyOf(toolset)}.name`) ??
      (toolset.display_name || getBuiltinToolLabel(toolset.name)),
    method: (toolset: Toolset, method: string) =>
      translated(`${keyOf(toolset)}.tools.${method}`) ??
      (toolset.available_methods?.find(({ name }) => name === method)
        ?.display_name ||
        method),
  };
}
