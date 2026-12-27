import { useTranslations } from "next-intl";
import { Brain, Eye, Wrench } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Checkbox } from "@/components/ui/checkbox";
import { ModelKindBadge } from "@/components/ui/model-kind-badge";
import { ProviderIcon } from "@/components/ui/provider-icon";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import type { ModelSpec, ProviderSpec } from "@/types/provider";

const CAPABILITIES = [
  { flag: "supports_function_calling", label: "capabilityTools", Icon: Wrench },
  { flag: "supports_vision", label: "capabilityVision", Icon: Eye },
  { flag: "supports_reasoning", label: "capabilityReasoning", Icon: Brain },
] as const;

const tokens = (count?: number | null) =>
  count == null ? "-" : count.toLocaleString();

const perMillion = (costPerToken?: string | null) =>
  costPerToken == null
    ? "-"
    : `$${(Number(costPerToken) * 1_000_000).toFixed(2)}`;

/** The provider's models to pick from. On a subscription there is no price to show. */
export default function ModelsTable({
  provider,
  models,
  selectedIds,
  onToggle,
  onToggleAll,
  onSubscription,
}: {
  provider: ProviderSpec;
  models: ModelSpec[];
  selectedIds: ReadonlySet<string>;
  onToggle: (model: ModelSpec, checked: boolean) => void;
  onToggleAll: (checked: boolean) => void;
  onSubscription: boolean;
}) {
  const t = useTranslations("ProviderConfigForm");
  const picked = models.filter((model) => selectedIds.has(model.id)).length;
  const number = "text-right tabular-nums text-muted-foreground";

  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead className="w-10 pl-3">
            <Checkbox
              aria-label={t("selectAllModels")}
              checked={
                picked === 0
                  ? false
                  : picked === models.length || "indeterminate"
              }
              onCheckedChange={(checked) => onToggleAll(checked === true)}
            />
          </TableHead>
          <TableHead>{t("columnModel")}</TableHead>
          <TableHead className="text-right">{t("columnContext")}</TableHead>
          {!onSubscription && (
            <>
              <TableHead className="text-right">
                {t("columnMaxOutput")}
              </TableHead>
              <TableHead className="text-right">{t("columnInput")}</TableHead>
              <TableHead className="text-right">{t("columnOutput")}</TableHead>
            </>
          )}
          <TableHead>{t("columnCapabilities")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {models.map((model) => {
          const selected = selectedIds.has(model.id);
          return (
            <TableRow
              key={model.id}
              className="cursor-pointer"
              onClick={() => onToggle(model, !selected)}
            >
              <TableCell className="pl-3">
                {/* In a form Radix mirrors every change as a click on a hidden
                    input beside the box; reaching the row, it would toggle again. */}
                <span
                  className="flex"
                  onClick={(event) => event.stopPropagation()}
                >
                  <Checkbox
                    aria-label={model.display_name}
                    checked={selected}
                    onCheckedChange={(checked) =>
                      onToggle(model, checked === true)
                    }
                  />
                </span>
              </TableCell>
              <TableCell>
                <div className="flex items-center gap-1.5 text-body font-medium">
                  {provider.icon_url && (
                    <ProviderIcon
                      iconUrl={provider.icon_url}
                      name={provider.name || model.display_name}
                      size="sm"
                    />
                  )}
                  <span>{model.display_name}</span>
                  <ModelKindBadge kind={model.kind} />
                </div>
              </TableCell>
              <TableCell className={number}>
                {tokens(model.context_window)}
              </TableCell>
              {!onSubscription && (
                <>
                  <TableCell className={number}>
                    {tokens(model.max_output_tokens)}
                  </TableCell>
                  <TableCell className={number}>
                    {perMillion(model.input_cost_per_token)}
                  </TableCell>
                  <TableCell className={number}>
                    {perMillion(model.output_cost_per_token)}
                  </TableCell>
                </>
              )}
              <TableCell>
                <div className="flex flex-wrap gap-1">
                  {CAPABILITIES.filter(({ flag }) => model[flag]).map(
                    ({ flag, label, Icon }) => (
                      <Badge
                        key={flag}
                        variant="secondary"
                        className="gap-1 px-1.5 py-0 text-meta"
                      >
                        <Icon className="h-2.5 w-2.5" />
                        {t(label)}
                      </Badge>
                    )
                  )}
                </div>
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}
