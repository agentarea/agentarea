"use client";

import React, {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  useTransition,
} from "react";
import { useTranslations } from "next-intl";
import { useSearchParams } from "next/navigation";
import { zodResolver } from "@hookform/resolvers/zod";
import { AlertCircle, Bot, Server } from "lucide-react";
import { Controller, useForm } from "react-hook-form";
import { z } from "zod";
import type {
  ProviderConfigCreate,
  ProviderConfigResponse,
  ProviderConfigUpdate,
  ProviderSpecWithModelsResponse,
} from "@/api/client/types.gen";
import {
  zProviderConfigCreate,
  zProviderConfigUpdate,
} from "@/api/client/zod.gen";
import { AdminOnlyState } from "@/components/AdminOnlyState";
import FormLabel from "@/components/FormLabel/FormLabel";
import { LoadingSpinner } from "@/components/LoadingSpinner";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { SearchableSelect } from "@/components/ui/searchable-select";
import { Skeleton } from "@/components/ui/skeleton";
import { useViewerCapabilities } from "@/components/ViewerCapabilities";
import {
  useWorkspacePathname,
  useWorkspaceRouter,
} from "@/hooks/useWorkspaceNavigation";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import {
  bulkCreateModelInstancesAction as bulkCreateModelInstances,
  createProviderConfigAction as createProviderConfig,
  deleteModelInstanceAction as deleteModelInstance,
  listModelSpecsByProviderAction as listModelSpecsByProvider,
  listProviderSpecsAction as listProviderSpecs,
  listProviderSpecsWithModelsAction as listProviderSpecsWithModels,
  updateProviderConfigAction as updateProviderConfig,
} from "@/lib/server-actions";
import { cn } from "@/lib/utils";
import {
  ModelSpec,
  ProviderConfigFormProps,
  ProviderSpec,
  SelectedModel,
} from "@/types/provider";
import BaseInfo from "./components/BaseInfo";
import ChatGptSignIn from "./components/ChatGptSignIn";
import ModelInstances from "./components/ModelInstances";
import { toSelectedModel } from "./components/selectedModel";

// A ChatGPT subscription provider signs in with ChatGPT instead of a key.
const CHATGPT_AUTH = "chatgpt";

const providerConfigCreateFormSchema = (signsIn: (specId: string) => boolean) =>
  zProviderConfigCreate.superRefine((data, ctx) => {
    if (signsIn(data.provider_spec_id)) return;
    if (!data.endpoint_url?.trim() && !data.api_key?.trim()) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ["api_key"],
        message:
          "API key is required (or set a custom endpoint URL for keyless proxies)",
      });
    }
  });

type ProviderConfigFormData = z.input<typeof zProviderConfigCreate>;

// A create that saved the config but not all of its models lands on the edit
// page; the reason travels with it so it is still on screen there.
const INSTANCES_ERROR_PARAM = "instancesError";

const zodIssues = (issues: z.ZodIssue[]) =>
  issues.map((issue) => ({ msg: `${issue.path.join(".")}: ${issue.message}` }));

export default function ProviderConfigForm({
  initialData,
  className,
  isEdit = false,
  preselectedProviderId,
  isClear = false,
  onAfterSubmit,
  onCancel,
  submitButtonText,
  cancelButtonText,
  showModelSelection = true,
  autoRedirect = true,
  existingModelInstances = [],
  planUsage,
}: ProviderConfigFormProps) {
  const router = useWorkspaceRouter();
  const pathname = useWorkspacePathname();
  const searchParams = useSearchParams();
  const { canAdminister } = useViewerCapabilities();
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [addingModel, setAddingModel] = useState(false);
  const [isLoading, setIsLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(() =>
    searchParams.get(INSTANCES_ERROR_PARAM)
  );
  const t = useTranslations("ProviderConfigForm");
  const tCommon = useTranslations("Common");
  const [selectedModels, setSelectedModels] = useState<SelectedModel[]>([]);
  const [providerSpecs, setProviderSpecs] = useState<ProviderSpec[]>([]);
  const [modelSpecs, setModelSpecs] = useState<ModelSpec[]>([]);
  const editedSpecId = isEdit ? initialData?.provider_spec_id : undefined;
  // A new ChatGPT subscription config is saved when its sign-in starts; the
  // form edits that config from then on.
  const [created, setCreated] = useState<ProviderConfigResponse | null>(null);
  const [signedInNow, setSignedInNow] = useState(false);
  const [isLoadingPlanModels, startLoadingPlanModels] = useTransition();
  const specsRef = useRef<ProviderSpec[]>([]);
  specsRef.current = providerSpecs;

  // The other lists hold only the models this workspace already discovered. A
  // ChatGPT subscription has no discovery, so its models are the catalog's.
  const fetchPlanModels = useCallback(
    async (providerSpecId: string): Promise<ModelSpec[]> => {
      const result = await listModelSpecsByProvider(providerSpecId);
      if (result.error) {
        throw new Error(
          apiErrorMessage(result, t("error.failedToLoadProviderSpecs"))
        );
      }
      return result.data ?? [];
    },
    [t]
  );

  const showPlanModels = async (providerSpecId: string) => {
    const models = await fetchPlanModels(providerSpecId);
    setModelSpecs((current) => [
      ...current.filter((model) => model.provider_spec_id !== providerSpecId),
      ...models,
    ]);
    return models;
  };

  // Load provider specs and model specs.
  // Pass { silent: true } to refresh without unmounting the form (used after
  // Discover Models so the child component keeps its local UI state).
  const loadData = useCallback(
    async (opts?: { silent?: boolean }) => {
      try {
        if (!opts?.silent) setIsLoading(true);
        const [providerSpecsResponse, providerSpecsWithModelsResponse] =
          await Promise.all([
            listProviderSpecs(),
            listProviderSpecsWithModels(),
          ]);

        const failed = providerSpecsResponse.error
          ? providerSpecsResponse
          : providerSpecsWithModelsResponse.error
            ? providerSpecsWithModelsResponse
            : null;
        if (failed) {
          throw new Error(
            apiErrorMessage(failed, t("error.failedToLoadProviderSpecs"))
          );
        }

        const specs = providerSpecsResponse.data || [];
        const specsWithModels = (providerSpecsWithModelsResponse.data ||
          []) as ProviderSpecWithModelsResponse[];

        // Extract and flatten model specs from the provider specs with models
        const models = specsWithModels.flatMap((spec) =>
          spec.models.map((model) => ({
            id: model.id,
            provider_spec_id: spec.id,
            model_name: model.model_name,
            display_name: model.display_name,
            description: model.description,
            kind: model.kind,
            context_window: model.context_window,
            max_output_tokens: model.max_output_tokens ?? null,
            input_cost_per_token: model.input_cost_per_token ?? null,
            output_cost_per_token: model.output_cost_per_token ?? null,
            supports_function_calling: model.supports_function_calling ?? false,
            supports_vision: model.supports_vision ?? false,
            supports_reasoning: model.supports_reasoning ?? false,
            is_active: model.is_active,
            created_at: model.created_at,
            updated_at: model.updated_at,
            default_context_strategy:
              (model as { default_context_strategy?: string | null })
                .default_context_strategy ?? null,
          }))
        );

        const editedSpec = specs.find((spec) => spec.id === editedSpecId);
        const planModels =
          editedSpec?.auth === CHATGPT_AUTH
            ? await fetchPlanModels(editedSpec.id)
            : null;

        setProviderSpecs(specs);
        setModelSpecs(
          planModels
            ? [
                ...models.filter(
                  (model) => model.provider_spec_id !== editedSpecId
                ),
                ...planModels,
              ]
            : models
        );
      } catch (err) {
        console.error("Failed to load provider specifications", err);
        setLoadError(
          err instanceof Error
            ? err.message
            : `${t("error.failedToLoadProviderSpecs")}: ${formatApiError(err)}`
        );
      } finally {
        setIsLoading(false);
      }
    },
    [t, editedSpecId, fetchPlanModels]
  );

  useEffect(() => {
    if (canAdminister) loadData();
  }, [loadData, canAdminister]);

  // Keep the message, drop it from the address bar so a reload does not
  // resurface a failure that is already handled.
  useEffect(() => {
    if (!searchParams.has(INSTANCES_ERROR_PARAM)) return;
    const params = new URLSearchParams(searchParams.toString());
    params.delete(INSTANCES_ERROR_PARAM);
    router.replace(`${pathname}${params.size ? `?${params}` : ""}`, {
      scroll: false,
    });
  }, [searchParams, pathname, router]);

  // Initialize react-hook-form
  const {
    control,
    handleSubmit,
    watch,
    setValue,
    formState: { errors, isValid },
    reset,
  } = useForm<ProviderConfigFormData>({
    resolver: zodResolver(
      isEdit
        ? zProviderConfigCreate
        : providerConfigCreateFormSchema(
            (id) =>
              specsRef.current.find((spec) => spec.id === id)?.auth ===
              CHATGPT_AUTH
          )
    ),
    defaultValues: {
      provider_spec_id:
        preselectedProviderId || initialData?.provider_spec_id || "",
      name: initialData?.name || "",
      api_key: "", // API key is not returned in responses for security
      endpoint_url: initialData?.endpoint_url || "",
      is_public: initialData?.is_public || false,
    },
    mode: "onChange",
  });

  const watchedProviderId = watch("provider_spec_id");
  const watchedName = watch("name");
  const watchedApiKey = watch("api_key");
  const watchedEndpointUrl = watch("endpoint_url");

  const selectedProvider = providerSpecs?.find?.(
    (spec) => spec.id === watchedProviderId
  );
  const signsInWithChatGpt = selectedProvider?.auth === CHATGPT_AUTH;
  const signedIn = signedInNow || (isEdit && !!initialData?.has_credential);
  const savedConfigId = (isEdit && initialData?.id) || created?.id;

  // Memoize availableModels to prevent infinite re-renders
  const availableModels = useMemo(() => {
    return (
      modelSpecs?.filter?.(
        (model) =>
          selectedProvider && model.provider_spec_id === selectedProvider.id
      ) || []
    );
  }, [modelSpecs, selectedProvider]);

  // Generate name for preselected provider
  useEffect(() => {
    if (
      preselectedProviderId &&
      selectedProvider &&
      !isEdit &&
      !initialData &&
      !watchedName
    ) {
      const providerName = selectedProvider.name || "";
      const randomNumber = Math.floor(100000 + Math.random() * 900000); // 6-digit random number
      setValue("name", `${providerName} Config - ${randomNumber}`);
    }
  }, [
    preselectedProviderId,
    selectedProvider,
    isEdit,
    initialData,
    watchedName,
    setValue,
  ]);

  // Set initial values when initialData is loaded
  useEffect(() => {
    if (initialData && isEdit) {
      setValue("provider_spec_id", initialData.provider_spec_id);
      setValue("name", initialData.name);
      setValue("endpoint_url", initialData.endpoint_url || "");
    }
  }, [initialData, isEdit, setValue]);

  // Initialize selected models from existing model instances when in edit mode
  useEffect(() => {
    if (isEdit && existingModelInstances.length > 0 && modelSpecs.length > 0) {
      const existingModels = existingModelInstances.map((instance) => {
        return {
          modelSpecId: instance.model_spec_id,
          instanceName: instance.name,
          description: instance.description || "",
          isPublic: instance.is_public,
        };
      });

      setSelectedModels(existingModels);
    }
  }, [isEdit, existingModelInstances, modelSpecs]);

  if (!canAdminister) {
    return <AdminOnlyState what="providerConfigs" />;
  }

  // Handle loading state
  if (isLoading) {
    return <LoadingSpinner />;
  }

  // Handle error state
  if (loadError) {
    return (
      <Alert variant="destructive">
        <AlertCircle className="h-4 w-4" />
        <AlertDescription className="flex flex-wrap items-center gap-3">
          {loadError}
          <Button
            type="button"
            size="xs"
            variant="outline"
            onClick={() => {
              setLoadError(null);
              void loadData();
            }}
          >
            {tCommon("retry")}
          </Button>
        </AlertDescription>
      </Alert>
    );
  }

  const handleProviderChange = (providerId: string | number) => {
    const selectedProvider = providerSpecs.find(
      (spec) => spec.id === providerId
    );
    const providerName = selectedProvider?.name || "";
    const randomNumber = Math.floor(100000 + Math.random() * 900000); // 6-digit random number

    setValue("provider_spec_id", providerId.toString());
    setValue("name", `${providerName} Config - ${randomNumber}`);

    setSelectedModels([]); // Reset selected models when provider changes
  };

  const saveConfig = async (
    data: ProviderConfigFormData
  ): Promise<ProviderConfigResponse> => {
    let providerResult;

    if (savedConfigId) {
      const updateData: ProviderConfigUpdate = {
        name: data.name,
        endpoint_url: data.endpoint_url === "" ? null : data.endpoint_url,
        is_public: data.is_public,
      };

      // Only include api_key if it's provided (not empty)
      if (data.api_key && data.api_key.trim() !== "") {
        updateData.api_key = data.api_key;
      }
      const parsedUpdate = zProviderConfigUpdate.safeParse(updateData);
      if (!parsedUpdate.success) {
        throw new Error(
          apiErrorMessage(
            { error: { detail: zodIssues(parsedUpdate.error.issues) } },
            t("error.saveFailed")
          )
        );
      }
      providerResult = await updateProviderConfig(
        savedConfigId,
        parsedUpdate.data
      );
    } else {
      const createData: ProviderConfigCreate = {
        provider_spec_id: data.provider_spec_id,
        name: data.name,
        api_key: data.api_key || "", // API key is required for creation, so this should never be undefined
        endpoint_url: data.endpoint_url === "" ? null : data.endpoint_url,
        is_public: data.is_public,
      };
      const parsedCreate = zProviderConfigCreate.safeParse(createData);
      if (!parsedCreate.success) {
        throw new Error(
          apiErrorMessage(
            { error: { detail: zodIssues(parsedCreate.error.issues) } },
            t("error.saveFailed")
          )
        );
      }
      providerResult = await createProviderConfig(parsedCreate.data);
    }

    const providerConfig = providerResult.data;
    if (providerResult.error || !providerConfig) {
      throw new Error(apiErrorMessage(providerResult, t("error.saveFailed")));
    }
    return providerConfig;
  };

  const createForSignIn = () =>
    new Promise<string | undefined>((resolve) => {
      void handleSubmit(
        async (data) => {
          setError(null);
          try {
            const config = await saveConfig(data);
            setCreated(config);
            resolve(config.id);
          } catch (err) {
            setError(
              err instanceof Error ? err.message : t("error.saveFailed")
            );
            resolve(undefined);
          }
        },
        () => resolve(undefined)
      )();
    });

  // The plan covers every model the provider lists, so a configuration with
  // none picked yet starts with all of them.
  const handleSignedIn = () => {
    setSignedInNow(true);
    if (!selectedProvider) return;
    startLoadingPlanModels(async () => {
      try {
        const models = await showPlanModels(selectedProvider.id);
        setSelectedModels((current) =>
          current.length > 0
            ? current
            : models.map((model) => toSelectedModel(selectedProvider, model))
        );
      } catch (err) {
        console.error("Failed to load the ChatGPT plan's models", err);
        setError(formatApiError(err));
      }
    });
  };

  const onSubmit = async (data: ProviderConfigFormData) => {
    setIsSubmitting(true);
    setError(null);

    try {
      const providerConfig = await saveConfig(data);

      // Step 2: Create model instances via the bulk endpoint to avoid N
      // round-trips when the user selects hundreds of models from a discovered
      // catalog. Deletes stay as individual calls (rare, small N).
      const bulkCreate = async (
        rows: {
          modelSpecId: string;
          instanceName: string;
          description: string;
          isPublic: boolean;
        }[]
      ) => {
        if (rows.length === 0) return { created: 0 };
        const { data, error } = await bulkCreateModelInstances({
          items: rows.map((m) => ({
            provider_config_id: providerConfig.id,
            model_spec_id: m.modelSpecId,
            name: m.instanceName,
            description: m.description,
            is_public: m.isPublic,
          })),
        });
        if (error || !data) {
          throw new Error(
            apiErrorMessage({ error }, "Failed to create model instances")
          );
        }
        const result = data as {
          succeeded_count: number;
          failed_count: number;
          failed: { index: number; model_spec_id: string; error: string }[];
        };
        if (result.failed_count > 0) {
          const sample = result.failed
            .slice(0, 3)
            .map((f) => f.error)
            .join("; ");
          throw new Error(
            t("error.modelInstancesPartial", {
              failed: result.failed_count,
              total: rows.length,
              sample,
            })
          );
        }
      };

      // The config is saved from here on: a model-instance failure must not
      // throw, or a retry re-creates the config and the rows that succeeded.
      let instancesError: string | null = null;
      try {
        if (!isEdit && selectedModels.length > 0 && showModelSelection) {
          await bulkCreate(selectedModels);
        } else if (isEdit && showModelSelection) {
          // Handle model instances for edit mode
          const existingModelSpecIds = existingModelInstances.map(
            (instance) => instance.model_spec_id
          );
          const selectedModelSpecIds = selectedModels.map(
            (model) => model.modelSpecId
          );

          // Find models to create (new selections)
          const modelsToCreate = selectedModels.filter(
            (model) => !existingModelSpecIds.includes(model.modelSpecId)
          );

          // Find models to delete (removed selections)
          const modelsToDelete = existingModelInstances.filter(
            (instance) => !selectedModelSpecIds.includes(instance.model_spec_id)
          );

          // Create new model instances in one bulk request
          if (modelsToCreate.length > 0) {
            await bulkCreate(modelsToCreate);
          }

          // Delete removed model instances
          if (modelsToDelete.length > 0) {
            const deletePromises = modelsToDelete.map(async (instance) => {
              const { error } = await deleteModelInstance(instance.id);

              if (error) {
                throw new Error(
                  apiErrorMessage(
                    { error },
                    `Failed to delete model instance "${instance.name}"`
                  )
                );
              }
            });

            await Promise.all(deletePromises);
          }
        }
      } catch (err) {
        console.error(
          "Provider configuration saved, but its model instances were not fully applied",
          err
        );
        instancesError =
          err instanceof Error ? err.message : t("error.unexpectedError");
      }

      // Call custom after submit handler if provided
      if (onAfterSubmit) {
        await onAfterSubmit(providerConfig);
      }

      if (instancesError) {
        setError(instancesError);
        if (isEdit) {
          router.refresh();
          return;
        }
      }

      // Redirect if autoRedirect is enabled and no custom handler. A new
      // ChatGPT subscription config lands on its page to sign in there.
      if (autoRedirect && !onAfterSubmit) {
        const query = instancesError
          ? `?${new URLSearchParams({ [INSTANCES_ERROR_PARAM]: instancesError })}`
          : "";
        router.push(
          instancesError || (signsInWithChatGpt && !isEdit && !created)
            ? `/models/edit/${providerConfig.id}${query}`
            : "/models"
        );
        return;
      }

      // Reset form only if creating and staying on the current page.
      if (!isEdit && !onAfterSubmit) {
        reset({
          provider_spec_id: "",
          name: "",
          api_key: "",
          endpoint_url: "",
          is_public: false,
        });
        setSelectedModels([]);
        setCreated(null);
        setSignedInNow(false);
      }
    } catch (err) {
      console.error("Failed to save provider configuration", err);
      setError(
        err instanceof Error
          ? err.message
          : `${t("error.saveFailed")}: ${formatApiError(err)}`
      );
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleCancel = () => {
    if (onCancel) {
      onCancel();
    } else if (autoRedirect) {
      router.push("/models");
    }
  };

  return (
    <form
      id="provider-config-form"
      onSubmit={(e) => {
        e.preventDefault();
        e.stopPropagation();
        // The pages' own save buttons submit this form too, so the guard lives here.
        if (addingModel) {
          setError(t("modelStillAdding"));
          return;
        }
        handleSubmit(onSubmit)(e);
      }}
      className={cn("form-content", className)}
    >
      {error && (
        <Alert variant="destructive">
          <AlertCircle className="h-4 w-4" />
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <div className={cn("mx-auto", "max-w-4xl")}>
        <div
          className={cn(
            "grid grid-cols-1 form-content",
            isClear ? "p-0" : "card card-shadow"
          )}
        >
          <div className="space-y-2">
            <FormLabel htmlFor="provider" icon={Server}>
              {t("provider")}
            </FormLabel>
            <Controller
              name="provider_spec_id"
              control={control}
              render={({ field }) => (
                <SearchableSelect
                  options={providerSpecs.map((spec) => ({
                    id: spec.id,
                    label: spec.name,
                    icon: spec.icon_url ?? undefined,
                  }))}
                  value={field.value}
                  onValueChange={handleProviderChange}
                  placeholder={t("selectProvider")}
                  disabled={
                    isEdit ||
                    !!created ||
                    (!!preselectedProviderId && !initialData)
                  }
                  emptyMessage={
                    <div className="flex h-full flex-col items-center justify-center gap-1">
                      <div className="flex h-7 w-7 items-center justify-center rounded-md bg-primary/20 dark:bg-primary-foreground/20">
                        <Bot className="h-5 w-5 text-link" />
                      </div>
                      <span className="text-muted-foreground">
                        {t("noProvidersFound")}
                      </span>
                    </div>
                  }
                />
              )}
            />
            {errors.provider_spec_id && (
              <p className="form-error">{errors.provider_spec_id.message}</p>
            )}
            {preselectedProviderId && !isEdit && !initialData && (
              <p className="note">{t("providerIsPreSelected")}</p>
            )}
          </div>

          <BaseInfo
            control={control}
            errors={errors}
            providerSpecId={watchedProviderId}
            isEdit={isEdit}
            credential={
              signsInWithChatGpt ? (
                <ChatGptSignIn
                  resolveConfigId={async () =>
                    savedConfigId ?? (await createForSignIn())
                  }
                  signedIn={signedIn}
                  onSignedIn={handleSignedIn}
                  planUsage={planUsage}
                />
              ) : undefined
            }
          />

          {selectedProvider &&
            showModelSelection &&
            (!signsInWithChatGpt || isEdit || signedIn) &&
            (isLoadingPlanModels ? (
              <Skeleton className="h-64 w-full" />
            ) : (
              <ModelInstances
                key={selectedProvider.id}
                selectedProvider={selectedProvider}
                availableModels={availableModels}
                selectedModels={selectedModels}
                setSelectedModels={setSelectedModels}
                isEdit={isEdit}
                providerConfigId={savedConfigId || undefined}
                apiKey={watchedApiKey ?? undefined}
                endpointUrl={watchedEndpointUrl ?? undefined}
                onModelsDiscovered={async () => {
                  if (signsInWithChatGpt) {
                    await showPlanModels(selectedProvider.id);
                  } else {
                    await loadData({ silent: true });
                  }
                }}
                onAddPendingChange={setAddingModel}
              />
            ))}
        </div>
      </div>

      {/* Submit Button - only show in sheet (when onCancel is provided) */}
      {onCancel && (
        <div className="flex justify-end space-x-4">
          <Button
            type="button"
            variant="outline"
            onClick={(e) => {
              e.preventDefault();
              e.stopPropagation();
              handleCancel();
            }}
          >
            {cancelButtonText || tCommon("cancel")}
          </Button>
          <Button
            type="submit"
            disabled={isSubmitting || !isValid || addingModel}
            onClick={(e) => {
              e.stopPropagation();
            }}
          >
            {isSubmitting
              ? isEdit
                ? t("loading.updating")
                : t("loading.creating")
              : submitButtonText ||
                (isEdit
                  ? t("updateConfiguration")
                  : t("createConfigurationWithModels", {
                      modelCount: selectedModels.length,
                    }))}
          </Button>
        </div>
      )}
    </form>
  );
}
