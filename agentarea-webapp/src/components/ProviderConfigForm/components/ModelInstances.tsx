import { useState } from "react";
import { useTranslations } from "next-intl";
import { Brain, RefreshCw } from "lucide-react";
import type { SkippedModelResponse } from "@/api/client";
import FormLabel from "@/components/FormLabel/FormLabel";
import { Button } from "@/components/ui/button";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import {
  discoverModelsAction,
  discoverModelsPreviewAction,
} from "@/lib/server-actions";
import { ModelSpec, ProviderSpec, SelectedModel } from "@/types/provider";
import AddModelSpec from "./AddModelSpec";
import { filterModelsByDiscovery } from "./modelDiscovery";
import ModelsTable from "./ModelsTable";
import { toSelectedModel } from "./selectedModel";

type ModelInstancesProps = {
  selectedProvider: ProviderSpec;
  availableModels: ModelSpec[];
  selectedModels: SelectedModel[];
  setSelectedModels: (models: SelectedModel[]) => void;
  isEdit?: boolean;
  providerConfigId?: string;
  apiKey?: string;
  endpointUrl?: string | null;
  onModelsDiscovered?: () => Promise<void> | void;
  onAddPendingChange?: (pending: boolean) => void;
};

export default function ModelInstances({
  selectedProvider,
  availableModels,
  selectedModels,
  setSelectedModels,
  isEdit = false,
  providerConfigId,
  apiKey,
  endpointUrl,
  onModelsDiscovered,
  onAddPendingChange,
}: ModelInstancesProps) {
  const t = useTranslations("ProviderConfigForm");
  const [isDiscovering, setIsDiscovering] = useState(false);
  const [discoverError, setDiscoverError] = useState<string | null>(null);
  const [discoverSummary, setDiscoverSummary] = useState<string | null>(null);
  const [discoveredModelNames, setDiscoveredModelNames] =
    useState<ReadonlySet<string> | null>(null);
  // In edit mode, the existing model instances are the source of truth and
  // should be visible immediately. In create mode, hide the registry-wide
  // model list until the user runs Discover so they only see models they
  // actually pulled from THIS provider/key. A ChatGPT subscription has no
  // discovery: the catalog's list is what the plan offers.
  const onSubscription = selectedProvider.auth === "chatgpt";
  const [hasDiscovered, setHasDiscovered] = useState<boolean>(
    isEdit || onSubscription
  );

  const visibleModels = filterModelsByDiscovery(
    availableModels,
    discoveredModelNames
  );

  const providerKey: string | undefined = selectedProvider?.provider_key;

  const handleDiscoverModels = async () => {
    setDiscoverError(null);
    setDiscoverSummary(null);
    if (!providerConfigId) {
      if (!providerKey) {
        setDiscoverError(t("selectProviderFirst"));
        return;
      }
      // Keyless proxies (custom endpoint, no auth) can still be discovered.
      if (
        (!apiKey || !apiKey.trim()) &&
        (!endpointUrl || !endpointUrl.trim())
      ) {
        setDiscoverError(t("enterApiKeyToDiscover"));
        return;
      }
    }
    setIsDiscovering(true);
    try {
      let totalCount = 0;
      let newCount = 0;
      let discoveredNames: string[] = [];
      let skipped: SkippedModelResponse[] = [];

      if (providerConfigId) {
        const result = await discoverModelsAction(providerConfigId);
        if (result.error) {
          setDiscoverError(apiErrorMessage(result, t("failedToDiscover")));
          return;
        }
        const data = result.data;
        totalCount = data?.discovered ?? 0;
        newCount = data?.new_models ?? 0;
        discoveredNames = data?.models.map((model) => model.model_name) ?? [];
        skipped = data?.skipped ?? [];
      } else {
        const result = await discoverModelsPreviewAction({
          provider_key: providerKey ?? "",
          api_key: apiKey?.trim() || "",
          endpoint_url: endpointUrl || null,
        });
        // The backend's reason, never a guess: a 500 is not a bad API key.
        if (result.error) {
          setDiscoverError(apiErrorMessage(result, t("failedToDiscover")));
          return;
        }
        const data = result.data;
        totalCount = data?.discovered ?? 0;
        newCount = data?.new_models ?? 0;
        discoveredNames = data?.models.map((model) => model.model_name) ?? [];
        skipped = data?.skipped ?? [];
      }

      const summary =
        newCount > 0
          ? t("discoveredCount", { totalCount, newCount })
          : t("discoveredCountNoNew", { totalCount });
      // `discovered` counts only the models that were kept. Reporting it alone
      // would present a partial discovery as a complete one, which is exactly
      // what the backend returns `skipped` to prevent.
      setDiscoverSummary(
        skipped.length > 0
          ? `${summary} ${t("discoveredSkipped", {
              skippedCount: skipped.length,
              names: skipped.map((model) => model.model_name).join(", "),
            })}`
          : summary
      );
      setDiscoveredModelNames(new Set(discoveredNames));
      setHasDiscovered(true);
      await onModelsDiscovered?.();
    } catch (err) {
      console.error("discover models failed", err);
      setDiscoverError(`${t("failedToDiscover")}: ${formatApiError(err)}`);
    } finally {
      setIsDiscovering(false);
    }
  };

  // Note: we deliberately do NOT auto-select discovered models. Providers like
  // OpenRouter return hundreds of models and selecting them all would create
  // hundreds of ModelInstance rows on submit. The user picks what they need.

  const handleModelToggle = (model: ModelSpec, checked: boolean) => {
    const others = selectedModels.filter((m) => m.modelSpecId !== model.id);
    setSelectedModels(
      checked ? [...others, toSelectedModel(selectedProvider, model)] : others
    );
  };

  const handleModelAdded = async (spec: {
    id: string;
    model_name: string;
    display_name: string;
  }) => {
    // Before a discovery in create mode the list shows only what was pulled or
    // added here, never the provider's whole catalog.
    setDiscoveredModelNames((names) =>
      names
        ? new Set([...names, spec.model_name])
        : hasDiscovered
          ? names
          : new Set([spec.model_name])
    );
    setHasDiscovered(true);
    if (!selectedModels.some((m) => m.modelSpecId === spec.id)) {
      setSelectedModels([
        ...selectedModels,
        toSelectedModel(selectedProvider, { ...spec, description: null }),
      ]);
    }
    await onModelsDiscovered?.();
  };

  // Keeps what is already picked, so an existing instance is not renamed.
  const handleToggleAll = (checked: boolean) => {
    const visibleIds = new Set(visibleModels.map((m) => m.id));
    const hidden = selectedModels.filter((m) => !visibleIds.has(m.modelSpecId));
    setSelectedModels(
      checked
        ? [
            ...selectedModels,
            ...visibleModels
              .filter((model) => !selectedIds.has(model.id))
              .map((model) => toSelectedModel(selectedProvider, model)),
          ]
        : hidden
    );
  };

  const selectedIds = new Set(selectedModels.map((m) => m.modelSpecId));
  const selectedCount = (
    <span className="note">
      {t("selectedModelsCount", {
        selectedCount: selectedModels.length,
        totalCount: visibleModels.length,
      })}
    </span>
  );
  const addModel = (
    <AddModelSpec
      providerSpecId={selectedProvider.id}
      onAdded={handleModelAdded}
      onPendingChange={onAddPendingChange}
    />
  );

  return (
    <div className="grid grid-cols-1 gap-4">
      <div className="space-y-1">
        <div className="flex items-center justify-between">
          <FormLabel icon={Brain}>{t("modelInstances")}</FormLabel>
          {onSubscription ? (
            visibleModels.length > 0 && selectedCount
          ) : (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={handleDiscoverModels}
              disabled={isDiscovering}
              className="h-7 gap-1.5 text-caption"
              title={
                providerConfigId
                  ? t("discoverModelsTooltip")
                  : t("testAndDiscoverTooltip")
              }
            >
              <RefreshCw className={isDiscovering ? "animate-spin" : ""} />
              {isDiscovering
                ? t("discovering")
                : providerConfigId
                  ? t("discoverModels")
                  : t("testAndDiscover")}
            </Button>
          )}
        </div>
        {discoverError && (
          <p role="alert" className="form-error">
            {discoverError}
          </p>
        )}
        {discoverSummary && (
          <p className="text-caption text-muted-foreground">
            {discoverSummary}
          </p>
        )}
        <p className="note">{t("pickModels")}</p>
        {!onSubscription && addModel}
      </div>

      <div className="space-y-2">
        {!onSubscription &&
          hasDiscovered &&
          visibleModels.length > 0 &&
          selectedCount}

        {!hasDiscovered ? (
          <div className="rounded-lg border border-dashed bg-muted/30 p-6 text-center">
            <Brain className="mx-auto mb-2 h-6 w-6 text-muted-foreground" />
            <p className="text-body font-medium">{t("noModelsLoaded")}</p>
            <p className="mt-1 text-caption text-muted-foreground">
              {t("noModelsLoadedHint", { action: t("testAndDiscover") })}
            </p>
          </div>
        ) : visibleModels.length === 0 ? (
          <div className="rounded-lg bg-background p-4 text-center text-body text-muted-foreground">
            {t("noModelsAvailableForThisProvider")}
          </div>
        ) : (
          <ModelsTable
            provider={selectedProvider}
            models={visibleModels}
            selectedIds={selectedIds}
            onToggle={handleModelToggle}
            onToggleAll={handleToggleAll}
            onSubscription={onSubscription}
          />
        )}
        {onSubscription && addModel}
      </div>
    </div>
  );
}
