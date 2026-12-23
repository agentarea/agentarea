"use client";

import React, {
  useEffect,
  useMemo,
  useRef,
  useState,
  useTransition,
} from "react";
import { useTranslations } from "next-intl";
import { X } from "lucide-react";
import { useFieldArray, useForm } from "react-hook-form";
import type { ImperativePanelHandle } from "react-resizable-panels";
import type {
  AgentPresetResponse,
  ApiKeyResponse,
  McpServerInstanceResponse,
  McpServerResponse,
  ModelInstanceResponse,
} from "@/api/client/types.gen";
import type { StreamOptions } from "@/app/w/[workspace]/(main)/triggers/create/streamOptions";
import FullChat from "@/components/Chat/FullChat";
import FormError from "@/components/FormError";
import { InfoPanelHeader } from "@/components/InfoPanel";
import { LoadingSpinner } from "@/components/LoadingSpinner";
import { Button } from "@/components/ui/button";
import Divider from "@/components/ui/divider";
import {
  ResizableHandle,
  ResizablePanel,
  ResizablePanelGroup,
} from "@/components/ui/resizable";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import UnsavedChangesGuard from "@/components/UnsavedChangesGuard";
import { useIsMobile } from "@/hooks/use-mobile";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { formatApiError } from "@/lib/api-errors";
import {
  defaultModelId as pickDefaultModelId,
  withDefaultModel,
  withPresetModel,
  type ModelSelection,
} from "@/lib/default-model";
import { cn } from "@/lib/utils";
import type { AddAgentFormState } from "../create/actions";
import {
  BasicInformation,
  BehaviorConfig,
  DelegationConfig,
  PresetPicker,
  SkillsConfig,
  TaskToolsConfig,
  ToolConfig,
  TriggersConfig,
} from "../create/components";
import {
  hasIncompleteTriggers,
  toTriggerDrafts,
  type TriggerDraft,
} from "../create/components/TriggersConfig";
import type { AgentFormValues, AgentSkill } from "../create/types";
import {
  preferredModelId,
  presetFormValues,
} from "../create/utils/agentPreset";
import A2AAccessConfig from "./A2AAccessConfig";
import { toAnswerCheckForm } from "./agentContract";
import { useChat } from "./ChatContext";
import {
  delegatesOf,
  taskToolsOf,
  withDelegates,
  withTaskTools,
} from "./delegationTools";
import type { DelegationData } from "./useAgentData";
import type { WorkspaceToolVerdicts } from "./workspaceToolPolicy";
import { WorkspaceToolVerdictsProvider } from "./WorkspaceToolVerdicts";

type MCPServer = McpServerResponse;
type LLMModelInstance = ModelInstanceResponse;

/** Edit only: where peers reach the agent over A2A, and its keys (null if unloaded). */
export type A2AAccess = { address: string; keys: ApiKeyResponse[] | null };

/**
 * A part of the form an agent page shows on its own. Every part edits the same
 * agent: the fields a page leaves out keep their values and save with it.
 */
export type AgentFormSection = "role" | "tools" | "skills" | "team";

interface AgentFormProps {
  mcpServers: MCPServer[];
  llmModelInstances: LLMModelInstance[];
  mcpInstanceList: McpServerInstanceResponse[];
  mcpInstancesFailed?: boolean;
  builtinTools: unknown[];
  /** What the workspace denies or holds for approval, shown beside each tool. */
  toolVerdicts: WorkspaceToolVerdicts;
  initialData?: Partial<AgentFormValues>;
  agentId?: string;
  delegation: DelegationData;
  a2aAccess?: A2AAccess | null;
  /** Create only: presets and trigger types, each `null` when it failed to load. */
  create?: {
    presets: AgentPresetResponse[] | null;
    streams: StreamOptions;
  };
  /** Edit only: this agent's schedules and channels. */
  triggers?: React.ReactNode;
  /** The parts to show; all of them when left out (creating an agent). */
  sections?: AgentFormSection[];
  onSubmit: (data: AgentFormValues) => Promise<AddAgentFormState>;
  submitButtonText?: string;
  submitButtonLoadingText?: string;
  onSuccess?: (result: AddAgentFormState) => void;
  onError?: (error: unknown) => void;
  isLoading?: boolean;
  className?: string;
  placeholder?: string;
  welcomeComponent?: React.ReactNode;
}

/** Share of the width the test chat opens to, in percent. */
const CHAT_PANEL_SIZE = 40;
const CHAT_SLIDE_MS = 300;
/** Panels ease to a new size, except while their handle is dragged. */
const slideClassName =
  "transition-[flex-grow] duration-300 ease-[cubic-bezier(0.4,0,0.2,1)] motion-reduce:transition-none";

export default function AgentForm({
  className,
  mcpServers,
  llmModelInstances,
  mcpInstanceList,
  mcpInstancesFailed,
  builtinTools,
  toolVerdicts,
  initialData,
  agentId,
  delegation,
  a2aAccess,
  create,
  triggers,
  sections,
  onSubmit,
  onSuccess,
  onError,
  isLoading = false,
  placeholder,
  welcomeComponent,
}: AgentFormProps) {
  const [_, startTransition] = useTransition();
  const router = useWorkspaceRouter();
  const formRef = useRef<HTMLFormElement>(null);
  const isMobile = useIsMobile();
  const { isChatOpen, setIsChatOpen } = useChat();
  // The test chat slides in and out instead of popping: its panel stays in
  // the group and grows from nothing; the chat itself mounts only while seen.
  const chatPanelRef = useRef<ImperativePanelHandle>(null);
  const [chatMounted, setChatMounted] = useState(isChatOpen);
  const [isResizing, setIsResizing] = useState(false);
  useEffect(() => {
    const panel = chatPanelRef.current;
    if (isChatOpen) {
      setChatMounted(true);
      panel?.resize(CHAT_PANEL_SIZE);
      return;
    }
    panel?.collapse();
    const timer = setTimeout(() => setChatMounted(false), CHAT_SLIDE_MS);
    return () => clearTimeout(timer);
  }, [isChatOpen]);
  const t = useTranslations("AgentsPage.form");
  const tCommon = useTranslations("Common");
  const [formError, setFormError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const defaultModelId = useMemo(
    () => pickDefaultModelId(llmModelInstances),
    [llmModelInstances]
  );
  // Who set model_id decides who may replace it: see ModelSource. Tracked rather
  // than read off the field, because a preselected default is not empty and must
  // still give way to a preset's preferred model. The default also fills an
  // edited agent without a model (a catalog fork).
  const [initialModel] = useState<ModelSelection>(() =>
    withDefaultModel(
      initialData?.model_id
        ? { modelId: initialData.model_id, source: "chosen" }
        : { modelId: "", source: "none" },
      defaultModelId
    )
  );
  const modelSource = useRef(initialModel.source);
  const {
    register,
    control,
    setValue,
    getValues,
    handleSubmit,
    watch,
    formState: { errors },
  } = useForm<AgentFormValues>({
    defaultValues: {
      name: initialData?.name || "",
      description: initialData?.description || "",
      instruction: initialData?.instruction || "",
      model_id: initialModel.modelId,
      client_id: initialData?.client_id || "",
      reasoning_effort: initialData?.reasoning_effort || "",
      tools_config: initialData?.tools_config || {
        mcp_server_configs: [],
        builtin_tools: [],
      },
      planning: initialData?.planning || false,
      a2ui_enabled: initialData?.a2ui_enabled || false,
      answer_check: initialData?.answer_check ?? toAnswerCheckForm(null),
    },
  });

  const {
    fields: toolFields,
    append: appendTool,
    remove: removeTool,
    replace: replaceTools,
  } = useFieldArray({
    control,
    name: "tools_config.mcp_server_configs",
  });

  const {
    fields: builtinToolFields,
    append: appendBuiltinTool,
    remove: removeBuiltinTool,
    replace: replaceBuiltinTools,
  } = useFieldArray({
    control,
    name: "tools_config.builtin_tools",
  });

  const {
    fields: openapiFields,
    append: appendOpenapiTool,
    remove: removeOpenapiTool,
    replace: replaceOpenapiTools,
  } = useFieldArray({
    control,
    name: "tools_config.openapi_configs",
  });

  // Watch agent name for chat header
  const watchedName = watch("name");
  const carriedTools = watch("tools_config.carried_tools") ?? [];
  const [agentName, setAgentName] = useState("");

  // Skills state (managed separately from react-hook-form)
  const [selectedSkills, setSelectedSkills] = useState<AgentSkill[]>(
    initialData?.skills || []
  );

  const [triggerDrafts, setTriggerDrafts] = useState<TriggerDraft[]>(() =>
    toTriggerDrafts(initialData?.triggers ?? [])
  );
  const [showTriggerErrors, setShowTriggerErrors] = useState(false);
  // Bumped when a save is refused, so the form brings the first problem into
  // view once the sections holding it have opened.
  const [revealRequest, setRevealRequest] = useState(0);
  useEffect(() => {
    if (!revealRequest) return;
    const timer = setTimeout(() => {
      const first = formRef.current?.querySelector<HTMLElement>(
        '[aria-invalid="true"], .form-error, [role="alert"]'
      );
      if (!first) return;
      first.scrollIntoView({ behavior: "smooth", block: "center" });
      if (first.matches("input, textarea"))
        first.focus({ preventScroll: true });
    }, 50);
    return () => clearTimeout(timer);
  }, [revealRequest]);
  const revealFirstError = () => setRevealRequest((request) => request + 1);
  const [selectedPresetId, setSelectedPresetId] = useState<string | null>(null);

  // What the form holds, fields, skills and triggers alike, to tell an edit
  // from what was last saved when someone leaves the page.
  const snapshot = () =>
    JSON.stringify([
      getValues(),
      selectedSkills.map((skill) => skill.id),
      triggerDrafts.map((draft) => draft.spec),
    ]);
  const snapshotRef = useRef(snapshot);
  useEffect(() => {
    snapshotRef.current = snapshot;
  });
  const savedSnapshot = useRef<string | null>(null);
  useEffect(() => {
    // After the first render's own setValue calls have settled.
    const timer = setTimeout(() => {
      savedSnapshot.current = snapshotRef.current();
    }, 0);
    return () => clearTimeout(timer);
  }, []);
  const isDirty = () =>
    savedSnapshot.current !== null && snapshot() !== savedSnapshot.current;

  const selectModel = (next: ModelSelection) => {
    modelSource.current = next.source;
    if (next.modelId !== getValues("model_id")) {
      setValue("model_id", next.modelId);
    }
  };

  useEffect(() => {
    setAgentName(watchedName || "New Agent");
  }, [watchedName]);

  useEffect(() => {
    const subscription = watch((_, { name, type }) => {
      // "change" is the user's own pick; setValue reports no type.
      if (name === "model_id" && type === "change") {
        modelSource.current = "chosen";
      }
      setFormError(null);
      setSaved(false);
    });
    return () => subscription.unsubscribe();
  }, [watch]);

  const handleSkillsChange = (skills: AgentSkill[]) => {
    setSelectedSkills(skills);
    setFormError(null);
    setSaved(false);
  };

  const applyPreset = (preset: AgentPresetResponse | null) => {
    const values = presetFormValues(preset);
    if (values.instruction !== undefined) {
      setValue("instruction", values.instruction);
    }
    replaceTools(values.tools_config.mcp_server_configs);
    replaceBuiltinTools(values.tools_config.builtin_tools ?? []);
    replaceOpenapiTools(values.tools_config.openapi_configs ?? []);
    setValue("tools_config.carried_tools", values.tools_config.carried_tools);
    setSelectedSkills(values.skills);
    setTriggerDrafts(toTriggerDrafts(values.triggers));
    setShowTriggerErrors(false);
    selectModel(
      withPresetModel(
        { modelId: getValues("model_id"), source: modelSource.current },
        preset ? preferredModelId(preset, llmModelInstances) : null,
        defaultModelId
      )
    );
    setSelectedPresetId(preset?.id ?? null);
  };

  const shows = (section: AgentFormSection) =>
    !sections || sections.includes(section);

  // Show loading spinner if data is still loading (hooks are already initialized above)
  if (isLoading) {
    return (
      <div className="flex h-64 items-center justify-center">
        <LoadingSpinner />
      </div>
    );
  }

  // Handle form submission with react-hook-form validation
  const handleFormSubmit = (data: AgentFormValues) => {
    const form = formRef.current;
    if (!form) return;

    if (create && hasIncompleteTriggers(triggerDrafts)) {
      setShowTriggerErrors(true);
      revealFirstError();
      return;
    }

    setFormError(null);
    setSaved(false);

    // Set form data attribute and dispatch event SYNCHRONOUSLY before async operations
    form.setAttribute("data-submitting", "true");
    form.dispatchEvent(
      new CustomEvent("form-submitting", { detail: { isSubmitting: true } })
    );

    // Include skills in the submission data
    const dataWithSkills = {
      ...data,
      skills: selectedSkills,
      ...(create ? { triggers: triggerDrafts.map((draft) => draft.spec) } : {}),
    };

    startTransition(async () => {
      let shouldKeepSubmitting = false;
      try {
        const result = await onSubmit(dataWithSkills);

        if (result.ok) {
          if (!create) setSaved(true);
          savedSnapshot.current = snapshotRef.current();

          if (onSuccess) {
            // Check if this is a creation (has id in result) - keep submitting state until navigation
            const createdId = result.fieldValues?.id;
            if (createdId) {
              shouldKeepSubmitting = true;
            }
            onSuccess(result);
          }
        } else {
          const formErrors = result.errors?._form ?? [];
          const fieldErrors = Object.entries(result.errors ?? {})
            .filter(([path]) => path !== "_form")
            .map(([path, messages]) => `${path}: ${messages.join(", ")}`);
          setFormError(
            formErrors.length > 0
              ? formErrors.join(", ")
              : [result.message ?? "", ...fieldErrors].join(" ")
          );
          revealFirstError();

          if (onError) {
            onError(result);
          }
        }
      } catch (error) {
        console.error("Agent save failed", error);
        setFormError(`${t("saveFailed")}: ${formatApiError(error)}`);
        revealFirstError();

        if (onError) {
          onError(error);
        }
      } finally {
        // Remove form data attribute when submission is complete
        // But keep it if this is a successful creation (will navigate away)
        if (!shouldKeepSubmitting && formRef.current) {
          formRef.current.removeAttribute("data-submitting");
          formRef.current.dispatchEvent(
            new CustomEvent("form-submitting", {
              detail: { isSubmitting: false },
            })
          );
        }
      }
    });
  };

  // Chat content component
  const chatContent = (
    <>
      <InfoPanelHeader
        className="border-b border-border"
        label={t("testAgent")}
        title={agentName || t("newAgent")}
        right={
          !isMobile && (
            <Button
              variant="ghost"
              size="icon"
              type="button"
              className="h-6 w-6"
              aria-label={t("closeTest")}
              onClick={() => setIsChatOpen(false)}
            >
              <X />
            </Button>
          )
        }
      />
      <div className="relative h-full py-5 px-3 flex-1 overflow-auto">
        <div className="absolute inset-0 bg-[url('/lines.png')] dark:bg-[url('/lines-dark.png')] bg-[size:450px_450px] bg-center bg-repeat opacity-20 pointer-events-none" />
        <div className="relative z-1 h-full">
          <FullChat
            agent={{ id: agentId || "new", name: agentName }}
            placeholder={
              placeholder ||
              t("chatPlaceholder", { name: agentName || t("newAgent") })
            }
            welcomeComponent={welcomeComponent}
          />
        </div>
      </div>
    </>
  );

  return (
    <WorkspaceToolVerdictsProvider verdicts={toolVerdicts}>
      <UnsavedChangesGuard isDirty={isDirty} />
      <ResizablePanelGroup
        direction="horizontal"
        className={cn("h-full w-full", className)}
      >
        <ResizablePanel
          id="agent-form-panel"
          order={1}
          defaultSize={isMobile || !isChatOpen ? 100 : 100 - CHAT_PANEL_SIZE}
          minSize={isMobile ? 100 : 30}
          className={cn(!isResizing && slideClassName)}
        >
          <form
            ref={formRef}
            id="agent-form"
            onSubmit={handleSubmit(handleFormSubmit, revealFirstError)}
            className="overflow-auto h-full py-5 pr-5"
          >
            {formError && <FormError className="mb-4">{formError}</FormError>}
            {saved && (
              <p
                className="mb-4 text-caption text-muted-foreground"
                role="status"
              >
                {tCommon("saved")}
              </p>
            )}
            {create && create.presets?.length !== 0 && (
              <>
                <PresetPicker
                  presets={create.presets}
                  selectedId={selectedPresetId}
                  onSelect={applyPreset}
                />
                <Divider />
              </>
            )}
            {joinWithDividers([
              shows("role") && (
                <BasicInformation
                  key="basic"
                  register={register}
                  control={control}
                  errors={errors}
                  setValue={setValue}
                  llmModelInstances={llmModelInstances}
                  suggestedName={create ? initialData?.name : undefined}
                  onOpenConfigSheet={() => {}}
                  onRefreshModels={() => router.refresh()}
                />
              ),
              shows("role") && (
                <BehaviorConfig
                  key="behavior"
                  register={register}
                  control={control}
                  errors={errors}
                />
              ),
              create ? (
                <TriggersConfig
                  key="triggers"
                  streams={create.streams}
                  drafts={triggerDrafts}
                  onDraftsChange={setTriggerDrafts}
                  showErrors={showTriggerErrors}
                />
              ) : (
                triggers && (
                  <React.Fragment key="triggers">{triggers}</React.Fragment>
                )
              ),
              shows("tools") && (
                <ToolConfig
                  key="tools"
                  control={control}
                  setValue={setValue}
                  getValues={getValues}
                  errors={errors}
                  toolFields={toolFields}
                  removeTool={removeTool}
                  appendTool={appendTool}
                  mcpServers={mcpServers}
                  mcpInstanceList={mcpInstanceList}
                  mcpInstancesFailed={mcpInstancesFailed}
                  builtinTools={builtinTools}
                  builtinToolFields={builtinToolFields}
                  removeBuiltinTool={removeBuiltinTool}
                  appendBuiltinTool={appendBuiltinTool}
                  openapiFields={openapiFields}
                  appendOpenapiTool={appendOpenapiTool}
                  removeOpenapiTool={removeOpenapiTool}
                />
              ),
              shows("skills") && (
                <SkillsConfig
                  key="skills"
                  selectedSkills={selectedSkills}
                  onSkillsChange={handleSkillsChange}
                />
              ),
              shows("team") && (
                <DelegationConfig
                  key="delegation"
                  agentId={agentId}
                  agents={delegation.agents}
                  secrets={delegation.secrets}
                  delegates={delegatesOf(carriedTools)}
                  onDelegatesChange={(delegates) =>
                    setValue(
                      "tools_config.carried_tools",
                      withDelegates(carriedTools, delegates)
                    )
                  }
                />
              ),
              shows("team") && (
                <TaskToolsConfig
                  key="tasks"
                  definitions={delegation.tasks}
                  agents={delegation.agents ?? []}
                  tasks={taskToolsOf(carriedTools)}
                  onTasksChange={(tasks) =>
                    setValue(
                      "tools_config.carried_tools",
                      withTaskTools(carriedTools, tasks)
                    )
                  }
                />
              ),
              shows("team") && agentId && a2aAccess && (
                <A2AAccessConfig
                  key="a2a"
                  agentId={agentId}
                  address={a2aAccess.address}
                  keys={a2aAccess.keys}
                />
              ),
            ])}
            {/* Submit button moved to header controls */}
          </form>
        </ResizablePanel>
        {!isMobile && (
          <>
            <ResizableHandle
              withHandle
              onDragging={setIsResizing}
              className={cn(!isChatOpen && "hidden")}
            />
            <ResizablePanel
              ref={chatPanelRef}
              id="agent-test-chat-panel"
              order={2}
              defaultSize={isChatOpen ? CHAT_PANEL_SIZE : 0}
              minSize={20}
              collapsible
              collapsedSize={0}
              // Dragging below the minimum closes the chat, like its X.
              onCollapse={() => setIsChatOpen(false)}
              className={cn(!isResizing && slideClassName)}
            >
              {chatMounted && (
                <div className="overflow-hidden h-full flex flex-col border-l border-border">
                  {chatContent}
                </div>
              )}
            </ResizablePanel>
          </>
        )}
      </ResizablePanelGroup>

      {/* Mobile chat sheet */}
      <Sheet open={isMobile ? isChatOpen : false} onOpenChange={setIsChatOpen}>
        <SheetContent
          side="right"
          className="w-full sm:max-w-lg flex flex-col p-0"
        >
          <SheetHeader className="sr-only">
            <SheetTitle>{t("testAgent")}</SheetTitle>
          </SheetHeader>
          <div className="overflow-hidden h-full flex flex-col">
            {chatContent}
          </div>
        </SheetContent>
      </Sheet>
    </WorkspaceToolVerdictsProvider>
  );
}

/** The blocks that are shown, a divider between each two. */
function joinWithDividers(blocks: React.ReactNode[]) {
  return blocks
    .filter((block) => block !== null && block !== undefined && block !== false)
    .flatMap((block, index) =>
      index === 0 ? [block] : [<Divider key={`divider-${index}`} />, block]
    );
}
