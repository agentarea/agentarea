import React, { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { Bot, Brain, Cpu, FileText, MessageSquare } from "lucide-react";
import {
  Control,
  Controller,
  FieldErrors,
  UseFormRegister,
  UseFormSetValue,
  useWatch,
} from "react-hook-form";
import type {
  ClientResponse,
  ModelInstanceResponse,
} from "@/api/client/types.gen";
import ConfigSheet from "@/components/ConfigSheet";
import FormLabel from "@/components/FormLabel/FormLabel";
import { HarnessIcon, harnessOf } from "@/components/harnesses";
import ProviderConfigForm from "@/components/ProviderConfigForm/ProviderConfigForm";
import { Button } from "@/components/ui/button";
import {
  GroupedSelect,
  type GroupedSelectGroup,
} from "@/components/ui/grouped-select";
import { Input } from "@/components/ui/input";
import { MarkdownTextarea } from "@/components/ui/markdown-textarea";
import { useProviderModelGroups } from "@/components/ui/provider-model-selector";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { StatusIndicator } from "@/components/ui/status-indicator";
import { Textarea } from "@/components/ui/textarea";
import { offeredLevel, runnerModel, runnerModels } from "@/lib/runner-models";
import { getRunnerStatusPresentation } from "@/lib/status";
import type { AgentFormValues } from "../../create/types";
import {
  listRunnerClientsAction,
  setRunnerModelAction,
} from "../../shared/runnerClientActions";
import { getNestedErrorMessage } from "../utils/formUtils";

// The Select's value for "the model's level": Radix refuses an empty item value.
const MODEL_DEFAULT = "default";

// A runner's model in the model picker: "runner:<client id>:<model>".
const RUNNER = "runner:";
const runnerValue = (clientId: string, model: string | null | undefined) =>
  `${RUNNER}${clientId}:${model ?? ""}`;
const parseRunnerValue = (value: string) => {
  if (!value.startsWith(RUNNER)) return null;
  const rest = value.slice(RUNNER.length);
  const colon = rest.indexOf(":");
  return { clientId: rest.slice(0, colon), model: rest.slice(colon + 1) };
};

type LLMModelInstance = ModelInstanceResponse;

type BasicInformationProps = {
  register: UseFormRegister<AgentFormValues>;
  control: Control<AgentFormValues>;
  errors: FieldErrors<AgentFormValues>;
  setValue: UseFormSetValue<AgentFormValues>;
  llmModelInstances: LLMModelInstance[];
  suggestedName?: string;
  onOpenConfigSheet?: () => void;
  onRefreshModels?: () => void;
};

const BasicInformation = ({
  register,
  control,
  errors,
  setValue,
  llmModelInstances,
  onRefreshModels,
  suggestedName,
}: BasicInformationProps) => {
  const [searchableSelectOpen, setSearchableSelectOpen] = useState(false);
  const [configSheetOpen, setConfigSheetOpen] = useState(false);
  const configSheetTriggerRef = useRef<HTMLButtonElement>(null);
  const t = useTranslations("AgentsPage.create");
  const tModels = useTranslations("ModelSelector");
  const tRunner = useTranslations("ClientsPage.runner");
  const platformGroups = useProviderModelGroups(llmModelInstances);
  const [nameReady, setNameReady] = useState(!suggestedName);
  useEffect(() => {
    if (suggestedName) setNameReady(true);
  }, [suggestedName]);

  const [runnerClients, setRunnerClients] = useState<ClientResponse[]>([]);
  const [runnerError, setRunnerError] = useState<string | null>(null);
  useEffect(() => {
    void listRunnerClientsAction().then((result) => {
      if (result.ok) setRunnerClients(result.clients);
      else setRunnerError(result.error);
    });
  }, []);
  const clientId = useWatch({ control, name: "client_id" });
  const runnerClient = runnerClients.find((c) => c.id === clientId) ?? null;
  const reasoningEffort = useWatch({ control, name: "reasoning_effort" });
  const currentRunnerModel = runnerClient
    ? runnerModel(runnerClient, runnerClient.default_model)
    : null;

  const keepOfferedLevel = (client: ClientResponse | undefined) => {
    const model = client ? runnerModel(client, client.default_model) : null;
    const level = offeredLevel(model, reasoningEffort);
    if (level !== (reasoningEffort ?? "")) {
      setValue("reasoning_effort", level, { shouldDirty: true });
    }
  };

  const saveRunnerModel = (client: ClientResponse, model: string) => {
    void setRunnerModelAction(client.id, model).then((result) => {
      if (result.ok) {
        setRunnerClients((all) =>
          all.map((c) => (c.id === result.client.id ? result.client : c))
        );
        keepOfferedLevel(result.client);
        setRunnerError(null);
      } else {
        setRunnerError(result.error);
      }
    });
  };

  // Each Codex or Claude Code client is one more place to run, its runner's
  // models its options; picking one gives the agent to that client.
  const runnerGroups = runnerClients.map((client): GroupedSelectGroup => {
    const status = getRunnerStatusPresentation(client.online ?? false);
    const statusLabel = tRunner(status.labelKey as "online" | "offline");
    const icon = <HarnessIcon kind={client.kind} className="h-4 w-4" />;
    const models = runnerModels(client);
    return {
      id: `${RUNNER}${client.id}`,
      label: client.name,
      description: harnessOf(client.kind).label,
      icon,
      end: (
        <StatusIndicator
          kind={status.kind}
          size="sm"
          aria-label={statusLabel}
          title={statusLabel}
        />
      ),
      items:
        models.length > 0
          ? models.map((model) => ({
              id: runnerValue(client.id, model.name),
              label: model.name,
              icon,
            }))
          : [
              {
                id: runnerValue(client.id, client.default_model),
                label: client.default_model || client.name,
                description: t("runnerModelsPending"),
                icon,
              },
            ],
    };
  });

  const handleConfigSheetOpenChange = (open: boolean) => {
    setConfigSheetOpen(open);
    if (open) {
      // Close SearchableSelect when ConfigSheet opens
      setSearchableSelectOpen(false);
    }
  };

  const handleCreateConfigClick = () => {
    // Programmatically click the ConfigSheet trigger button
    configSheetTriggerRef.current?.click();
    setSearchableSelectOpen(false);
  };

  const handleAfterSubmit = () => {
    // Обновить список моделей после создания конфигурации
    onRefreshModels?.();
    // Закрыть sheet после успешного создания
    setConfigSheetOpen(false);
  };

  const handleCancel = () => {
    // Закрыть sheet при отмене
    setConfigSheetOpen(false);
  };

  return (
    <div>
      {/* <h2 className="mb-6 label">
        <Sparkles className="h-5 w-5 text-accent" /> Basic Information
      </h2> */}
      <div className="form-content">
        {/* Name and model side by side where the form is wide enough. */}
        <div className="grid gap-5 lg:grid-cols-2">
          <div className="space-y-2">
            <FormLabel htmlFor="name" icon={Bot} required>
              {t("agentName")}
            </FormLabel>
            <Input
              id="name"
              {...register("name", { required: t("nameRequired") })}
              readOnly={Boolean(suggestedName) && !nameReady}
              defaultValue={suggestedName}
              onFocus={
                suggestedName
                  ? (event) => {
                      if (event.currentTarget.value === suggestedName) {
                        event.currentTarget.select();
                      }
                    }
                  : undefined
              }
              placeholder={t("agentNamePlaceholder")}
              // className="mt-2 text-lg px-4 py-3 border-2 border-slate-200 focus:border-blue-400 transition-colors"
              aria-invalid={!!getNestedErrorMessage(errors, "name")}
            />
            {getNestedErrorMessage(errors, "name") && (
              <p className="form-error">
                {getNestedErrorMessage(errors, "name")}
              </p>
            )}
          </div>
          <div className="space-y-2">
            <FormLabel htmlFor="model_id" icon={Cpu} required>
              {t("llmModel")}
            </FormLabel>
            <Controller
              name="model_id"
              control={control}
              rules={{
                validate: (modelId, values) =>
                  Boolean(values.client_id || modelId) || t("modelRequired"),
              }}
              render={({ field }) => (
                <GroupedSelect
                  id="model_id"
                  groups={[...platformGroups, ...runnerGroups]}
                  value={
                    runnerClient
                      ? runnerValue(runnerClient.id, runnerClient.default_model)
                      : field.value
                  }
                  onValueChange={(value) => {
                    const runner = parseRunnerValue(value);
                    if (!runner) {
                      setValue("client_id", "", { shouldDirty: true });
                      field.onChange(value);
                      return;
                    }
                    const client = runnerClients.find(
                      (c) => c.id === runner.clientId
                    );
                    setValue("client_id", runner.clientId, {
                      shouldDirty: true,
                    });
                    keepOfferedLevel(client);
                    if (
                      client &&
                      runner.model &&
                      runner.model !== client.default_model
                    ) {
                      saveRunnerModel(client, runner.model);
                    }
                  }}
                  placeholder={t("selectModel")}
                  groupsTitle={t("runsOn")}
                  itemsTitle={tModels("models")}
                  searchPlaceholder={tModels("search")}
                  noResults={tModels("noModels")}
                  invalid={!!getNestedErrorMessage(errors, "model_id")}
                  open={searchableSelectOpen}
                  onOpenChange={setSearchableSelectOpen}
                  onAddGroup={handleCreateConfigClick}
                  emptyMessage={
                    <div className="flex flex-col items-center gap-2 px-6">
                      <div>{t("noConfigurationsYet")}</div>
                      <div className="note">
                        {t("createAndUseProviderConfiguration")}
                      </div>
                      <Button
                        size="sm"
                        onClick={handleCreateConfigClick}
                        className="mt-2"
                      >
                        {t("createConfiguration")}
                      </Button>
                    </div>
                  }
                />
              )}
            />
            {runnerClient && <p className="note">{t("runnerModelHint")}</p>}
            {runnerError && <p className="form-error">{runnerError}</p>}
            {getNestedErrorMessage(errors, "model_id") && (
              <p className="form-error">
                {getNestedErrorMessage(errors, "model_id")}
              </p>
            )}
          </div>
          {currentRunnerModel &&
            currentRunnerModel.reasoningLevels.length > 0 && (
              <div className="space-y-2">
                <FormLabel htmlFor="reasoning_effort" icon={Brain}>
                  {t("reasoningLevel")}
                </FormLabel>
                <Controller
                  name="reasoning_effort"
                  control={control}
                  render={({ field }) => (
                    <Select
                      value={field.value || MODEL_DEFAULT}
                      onValueChange={(value) =>
                        field.onChange(value === MODEL_DEFAULT ? "" : value)
                      }
                    >
                      <SelectTrigger id="reasoning_effort">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value={MODEL_DEFAULT}>
                          {currentRunnerModel.defaultReasoning
                            ? t("reasoningModelDefaultLevel", {
                                level: currentRunnerModel.defaultReasoning,
                              })
                            : t("reasoningModelDefault")}
                        </SelectItem>
                        {currentRunnerModel.reasoningLevels.map((level) => (
                          <SelectItem key={level} value={level}>
                            {level}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  )}
                />
                <p className="note">{t("reasoningLevelHint")}</p>
              </div>
            )}
        </div>
        <div className="space-y-2">
          <FormLabel htmlFor="description" icon={FileText} optional>
            {t("description")}
          </FormLabel>
          <Textarea
            id="description"
            {...register("description")}
            placeholder={t("descriptionPlaceholder")}
            // Two lines to start, growing with the text up to 15rem.
            className="min-h-[60px] max-h-60 resize-none [field-sizing:content]"
            aria-invalid={!!getNestedErrorMessage(errors, "description")}
          />
          {getNestedErrorMessage(errors, "description") && (
            <p className="form-error">
              {getNestedErrorMessage(errors, "description")}
            </p>
          )}
        </div>
        <div className="space-y-2">
          <FormLabel htmlFor="instruction" icon={MessageSquare}>
            {t("instruction")}
          </FormLabel>
          <Controller
            name="instruction"
            control={control}
            render={({ field }) => (
              <MarkdownTextarea
                id="instruction"
                value={field.value || ""}
                onChange={field.onChange}
                placeholder={t("instructionPlaceholder")}
                // Grows with the instruction, scrolling only past half the screen.
                className="min-h-[200px] max-h-[50vh] resize-none"
                aria-invalid={!!getNestedErrorMessage(errors, "instruction")}
              />
            )}
          />
          {getNestedErrorMessage(errors, "instruction") && (
            <p className="form-error">
              {getNestedErrorMessage(errors, "instruction")}
            </p>
          )}
        </div>
      </div>

      {/* ConfigSheet rendered outside of SearchableSelect */}
      <ConfigSheet
        title={t("createConfiguration")}
        className="md:min-w-[500px]"
        description=""
        triggerClassName="hidden"
        open={configSheetOpen}
        onOpenChange={handleConfigSheetOpenChange}
        triggerRef={configSheetTriggerRef}
      >
        <ProviderConfigForm
          className="overflow-y-auto pb-6"
          onAfterSubmit={handleAfterSubmit}
          onCancel={handleCancel}
          isClear={true}
          autoRedirect={false}
        />
      </ConfigSheet>
    </div>
  );
};

export default BasicInformation;
