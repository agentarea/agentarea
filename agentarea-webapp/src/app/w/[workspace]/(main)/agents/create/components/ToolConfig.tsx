import React, { useCallback, useEffect, useMemo, useState } from "react";
import { useTranslations } from "next-intl";
import { Pencil, Plug, Wrench } from "lucide-react";
import {
  Control,
  FieldErrors,
  UseFieldArrayAppend,
  UseFieldArrayReturn,
  UseFormGetValues,
  UseFormSetValue,
  useWatch,
} from "react-hook-form";
import type { McpServerResponse } from "@/api/client/types.gen";
import { OpenAPIConnectionMark } from "@/app/w/[workspace]/(main)/connections/components/MCPCard";
import type { OpenAPIConnection } from "@/app/w/[workspace]/(main)/connections/types";
import AccordionControl from "@/components/AccordionControl";
import ConfigSheet from "@/components/ConfigSheet";
import { ConnectionKindBadge } from "@/components/ConnectionKindBadge";
import EntityMark from "@/components/EntityMark";
import FormError from "@/components/FormError";
import FormLabel from "@/components/FormLabel/FormLabel";
import { MCPInstanceConfigForm } from "@/components/MCPInstanceConfigForm";
import { PickerPanel } from "@/components/ResourcePicker/PickerPanel";
import SectionLoadError from "@/components/SectionLoadError";
import { Button } from "@/components/ui/button";
import { EntityAvatar } from "@/components/ui/entity-avatar";
import { Switch } from "@/components/ui/switch";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { deterministicHue } from "@/lib/avatar-hue";
import { mcpIdentity } from "@/lib/entity-identity";
import {
  McpAvailableTool,
  McpInstance,
  mcpRefIdentity,
  resolveMcpRef,
} from "@/lib/mcp/resolveMcpRef";
import {
  checkMCPServerInstanceConfigurationAction as checkMCPServerInstanceConfiguration,
  createMCPServerInstanceAction as createMCPServerInstance,
  getMCPServerInstanceAction as getMCPServerInstance,
  listOpenAPIConnectionsAction as listOpenAPIConnections,
  updateMCPServerInstanceAction as updateMCPServerInstance,
} from "@/lib/server-actions";
import type {
  AgentFormValues,
  BuiltinToolConfig,
  MCPToolConfig,
} from "../types";
import { getNestedErrorMessage } from "../utils/formUtils";
import { pickedCount, toolPacks, type Toolset } from "../utils/toolPacks";
import {
  ConnectionsToolsTab,
  type ToolConnection,
} from "./ConnectionsToolsTab";
import {
  enabledMcpToolCount,
  McpToolSettings,
  type McpToolState,
} from "./McpToolSettings";
import { MethodsList } from "./MethodsList";
import { SelectedItemRow, SelectedItems } from "./SelectedItemRow";
import { ToolPacks } from "./ToolPacks";

type MCPServer = McpServerResponse;

/** How many of a tool's methods the agent gets, quiet at the row's edge. */
const countLabel = (picked: number, total: number) => (
  <span className="text-caption tabular-nums text-muted-foreground">
    {picked}/{total}
  </span>
);

type ToolConfigProps = {
  control: Control<AgentFormValues>;
  setValue: UseFormSetValue<AgentFormValues>;
  getValues: UseFormGetValues<AgentFormValues>;
  errors: FieldErrors<AgentFormValues>;
  toolFields: UseFieldArrayReturn<
    AgentFormValues,
    "tools_config.mcp_server_configs",
    "id"
  >["fields"];
  removeTool: (index: number) => void;
  appendTool: UseFieldArrayAppend<
    AgentFormValues,
    "tools_config.mcp_server_configs"
  >;
  mcpServers: MCPServer[];
  mcpInstanceList: McpInstance[];
  /** The MCP connections could not be listed (the page's server render). */
  mcpInstancesFailed?: boolean;
  /** The catalogue of the platform's own toolsets. */
  builtinTools: Toolset[];
  onBuiltinToolsChange: (tools: BuiltinToolConfig[]) => void;
  openapiFields?: UseFieldArrayReturn<
    AgentFormValues,
    "tools_config.openapi_configs",
    "id"
  >["fields"];
  removeOpenapiTool?: (index: number) => void;
  appendOpenapiTool?: UseFieldArrayAppend<
    AgentFormValues,
    "tools_config.openapi_configs"
  >;
};

const ToolConfig = ({
  control,
  setValue,
  getValues,
  errors,
  toolFields,
  removeTool,
  appendTool,
  mcpServers,
  mcpInstanceList,
  mcpInstancesFailed = false,
  builtinTools,
  onBuiltinToolsChange,
  openapiFields,
  removeOpenapiTool,
  appendOpenapiTool,
}: ToolConfigProps) => {
  const [accordionValue, setAccordionValue] = useState<string>("tools");
  // A refused save opens the section, so the tool it points at is seen.
  const hasToolErrors = Boolean(errors.tools_config);
  useEffect(() => {
    if (hasToolErrors) setAccordionValue("tools");
  }, [hasToolErrors]);
  const [isSheetOpen, setIsSheetOpen] = useState(false);
  const [toolQuery, setToolQuery] = useState("");
  const t = useTranslations("AgentsPage");
  const watchedOpenapiConfigs = useWatch({
    control,
    name: "tools_config.openapi_configs",
  });
  const selectedBuiltinTools =
    useWatch({ control, name: "tools_config.builtin_tools" }) ?? [];
  const packs = toolPacks(builtinTools, selectedBuiltinTools);
  const watchedMcpConfigs = useWatch({
    control,
    name: "tools_config.mcp_server_configs",
  });
  // Entries the form does not edit, kept as they came. A connection entry
  // among them names a connection the workspace no longer sees (ADR-0071):
  // the run skips it, so it is shown as not connected and can be removed.
  const carriedTools = useWatch({
    control,
    name: "tools_config.carried_tools",
  });
  const missingConnections = (carriedTools ?? []).filter(
    (tool) => tool.type === "connection"
  );
  const removeMissingConnection = (name: string) =>
    setValue(
      "tools_config.carried_tools",
      (carriedTools ?? []).filter(
        (tool) => !(tool.type === "connection" && tool.name === name)
      ),
      { shouldDirty: true }
    );
  // Picked tools whose settings are shown under their row.
  const [openTools, setOpenTools] = useState<string[]>([]);
  const toggleTool = (key: string) =>
    setOpenTools((keys) =>
      keys.includes(key) ? keys.filter((open) => open !== key) : [...keys, key]
    );
  const tMcp = useTranslations("MCPServersPage.createInstance");
  const tCommon = useTranslations("Common");

  // Configure server overlay (like marketplace, but in sheet)
  const [configureServerSheetOpen, setConfigureServerSheetOpen] =
    useState(false);
  const [selectedServer, setSelectedServer] = useState<MCPServer | null>(null);
  const [isEditingInstance, setIsEditingInstance] = useState(false);
  const [editingInstanceId, setEditingInstanceId] = useState<string | null>(
    null
  );
  const [instanceName, setInstanceName] = useState("");
  const [instanceDescription, setInstanceDescription] = useState("");
  const [envVars, setEnvVars] = useState<Record<string, string>>({});
  const [isChecking, setIsChecking] = useState(false);
  const [isCreating, setIsCreating] = useState(false);
  const [validationResult, setValidationResult] = useState<{
    valid: boolean;
    errors: string[];
    warnings: string[];
  } | null>(null);
  const [sheetError, setSheetError] = useState<string | null>(null);
  const [editError, setEditError] = useState<string | null>(null);

  // Keep a local copy of active instances so the list updates immediately after creation
  const [activeInstances, setActiveInstances] = useState<McpInstance[]>(
    mcpInstanceList || []
  );
  useEffect(() => {
    setActiveInstances(mcpInstanceList || []);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [JSON.stringify(mcpInstanceList)]);

  // OpenAPI connections state
  const [openapiConnections, setOpenapiConnections] = useState<
    OpenAPIConnection[]
  >([]);
  const [loadingOpenapiConnections, setLoadingOpenapiConnections] =
    useState(false);
  const [openapiLoadError, setOpenapiLoadError] = useState<string | null>(null);

  const loadOpenapiConnections = useCallback(() => {
    setLoadingOpenapiConnections(true);
    setOpenapiLoadError(null);
    listOpenAPIConnections()
      .then((result) => {
        if (result.error) {
          setOpenapiLoadError(
            apiErrorMessage(result, t("create.loadOpenapiConnectionsFailed"))
          );
          return;
        }
        const items = (result.data || []) as OpenAPIConnection[];
        setOpenapiConnections(Array.isArray(items) ? items : []);
      })
      .catch((err) => {
        console.error("Failed to load OpenAPI connections:", err);
        setOpenapiLoadError(
          `${t("create.loadOpenapiConnectionsFailed")}: ${formatApiError(err)}`
        );
      })
      .finally(() => {
        setLoadingOpenapiConnections(false);
      });
  }, [t]);

  useEffect(() => {
    loadOpenapiConnections();
  }, [loadOpenapiConnections]);

  const handleAddOpenapiConnection = (connection: OpenAPIConnection) => {
    if (!appendOpenapiTool) return;
    const alreadyAdded = openapiFields?.some(
      (f) => f.openapi_connection_id === connection.id
    );
    if (alreadyAdded) return;
    const operations = connection.available_tools ?? [];
    appendOpenapiTool({
      openapi_connection_id: connection.id,
      openapi_connection_name: connection.name,
      allowed_tools: operations.length
        ? operations.map((operation) => operation.name)
        : null,
    });
  };

  const handleRemoveOpenapiConnection = (connectionId: string) => {
    if (!removeOpenapiTool) return;
    const index = openapiFields?.findIndex(
      (f) => f.openapi_connection_id === connectionId
    );
    if (index !== undefined && index !== -1) {
      removeOpenapiTool(index);
    }
  };

  const handleOpenapiToolToggle = (
    connectionId: string,
    toolName: string,
    enabled: boolean
  ) => {
    if (!setValue || !openapiFields) return;
    const index = openapiFields.findIndex(
      (f) => f.openapi_connection_id === connectionId
    );
    if (index === -1) return;

    const connection = openapiConnections.find((c) => c.id === connectionId);
    const allToolNames = (connection?.available_tools || []).map((t) => t.name);

    // null means "all, including ones added later" — materialise on first toggle
    const current =
      getValues(`tools_config.openapi_configs.${index}.allowed_tools`) ??
      allToolNames;

    let updated: string[];
    if (enabled) {
      updated = current.includes(toolName) ? current : [...current, toolName];
    } else {
      updated = current.filter((t) => t !== toolName);
    }

    setValue(`tools_config.openapi_configs.${index}.allowed_tools`, updated);
  };

  const handleOpenapiAllTools = (index: number, all: boolean) => {
    const connectionId = getValues(
      `tools_config.openapi_configs.${index}.openapi_connection_id`
    );
    const connection = openapiConnections.find((c) => c.id === connectionId);
    setValue(
      `tools_config.openapi_configs.${index}.allowed_tools`,
      all ? null : (connection?.available_tools ?? []).map((t) => t.name)
    );
  };

  // Tools discovered for an MCP instance (top-level `tools` from verification,
  // or json_spec.available_tools for older/bundle specs) — normalized by the
  // shared resolver.
  const getInstanceTools = (instance: McpInstance): McpAvailableTool[] => {
    const res = resolveMcpRef(instance.id, activeInstances, mcpServers);
    return res.status === "instance" ? res.availableTools : [];
  };

  // Known tools start as an explicit, fully ticked list; unknown ones start in
  // the visible "all tools" mode.
  const initialMcpAllowedTools = (
    tools: McpAvailableTool[]
  ): MCPToolConfig[] | null =>
    tools.length
      ? tools.map((tool) => ({
          tool_name: tool.name,
          requires_user_confirmation: false,
        }))
      : null;

  const createdInstanceTools = (created: McpInstance): McpAvailableTool[] => {
    const res = resolveMcpRef(created.id, [created], mcpServers);
    return res.status === "instance" ? res.availableTools : [];
  };

  // Agents reference an MCP by instance UUID; resolveMcpRef mirrors the runtime.
  const resolveInstanceTrigger = (mcpServerId: string) => {
    const res = resolveMcpRef(mcpServerId, activeInstances, mcpServers);
    if (res.status === "instance") {
      return {
        id: res.instance.id,
        name: res.instance.name,
        description: res.instance.description ?? undefined,
        identity: res.identity,
        available_tools: res.availableTools,
      };
    }
    if (res.status === "server") {
      return {
        id: res.server.id,
        name: res.server.name,
        description: res.server.description ?? undefined,
        identity: res.identity,
        available_tools: [] as McpAvailableTool[],
      };
    }
    // Dangling ref (instance deleted, or never created by an old bundle
    // install). Render a neutral row instead of an error banner.
    return {
      id: mcpServerId,
      name: mcpServerId,
      label: mcpServerId,
      description: "",
      identity: mcpIdentity({}),
      available_tools: [] as McpAvailableTool[],
    };
  };

  // An OpenAPI connection's operations, picked one by one; with "all tools"
  // on, every one is ticked.
  const renderOpenapiOperations = (connectionId: string, wide = false) => {
    const index = (openapiFields ?? []).findIndex(
      (field) => field.openapi_connection_id === connectionId
    );
    const connection = openapiConnections.find((c) => c.id === connectionId);
    const operations = connection?.available_tools ?? [];
    if (index === -1 || !operations.length) return null;
    const allowed = watchedOpenapiConfigs?.[index]?.allowed_tools ?? null;
    return (
      <MethodsList
        wide={wide}
        label={t("create.openapiOperationsLabel")}
        methods={operations}
        selectedMethods={Object.fromEntries(
          operations.map((operation) => [
            operation.name,
            allowed === null || allowed.includes(operation.name),
          ])
        )}
        onMethodToggle={(name, checked) =>
          handleOpenapiToolToggle(connectionId, name, checked)
        }
        toolName={`openapi-${connectionId}`}
        showSelectAll
        onSelectAll={(checked) =>
          setValue(
            `tools_config.openapi_configs.${index}.allowed_tools`,
            checked ? operations.map((operation) => operation.name) : []
          )
        }
      />
    );
  };

  const handleMcpToolState = (
    index: number,
    tools: McpAvailableTool[],
    toolName: string,
    state: McpToolState
  ) => {
    // null means "all, including ones added later" — materialise on first toggle
    const current: MCPToolConfig[] =
      getValues(`tools_config.mcp_server_configs.${index}.allowed_tools`) ??
      tools.map((tool) => ({ tool_name: tool.name }));
    const requiresApproval = state === "approval_required";
    const next =
      state === "disabled"
        ? current.filter((config) => config.tool_name !== toolName)
        : current.some((config) => config.tool_name === toolName)
          ? current.map((config) =>
              config.tool_name === toolName
                ? { ...config, requires_user_confirmation: requiresApproval }
                : config
            )
          : [
              ...current,
              {
                tool_name: toolName,
                requires_user_confirmation: requiresApproval,
              },
            ];
    setValue(`tools_config.mcp_server_configs.${index}.allowed_tools`, next);
  };

  const handleAddTools = (servers: McpInstance[]) => {
    if (!servers?.length) return;

    const configs = servers.map((server) => ({
      mcp_server_id: server.id,
      allowed_tools: initialMcpAllowedTools(getInstanceTools(server)),
    }));

    appendTool(configs);
  };

  const handleRemoveTool = (serverId: string) => {
    const idx = toolFields.findIndex((item) => item.mcp_server_id === serverId);
    if (idx !== -1) {
      removeTool(idx);
    }
  };

  const handleAddConfigurationTools = (server: MCPServer) => {
    setSelectedServer(server);
    setIsEditingInstance(false);
    setEditingInstanceId(null);
    setInstanceName(tMcp("defaults.name", { serverName: server.name }));
    setInstanceDescription(
      tMcp("defaults.description", { serverName: server.name })
    );
    const initialEnv: Record<string, string> = {};
    (server.env_schema || []).forEach((envVar) => {
      const name = (envVar && (envVar.name as string)) || "";
      if (!name) return;
      const defVal = (envVar.default as string | undefined) || "";
      initialEnv[name] = defVal;
    });
    setEnvVars(initialEnv);
    setValidationResult(null);
    setSheetError(null);
    setConfigureServerSheetOpen(true);
  };

  const editTool = async (index: number) => {
    const tool = toolFields[index];
    if (!tool) return;
    setEditError(null);
    try {
      const instanceId = tool.mcp_server_id;
      const result = await getMCPServerInstance(instanceId);
      const instance = result.data;
      if (result.error || !instance) {
        setEditError(apiErrorMessage(result, t("create.loadInstanceFailed")));
        return;
      }
      const serverSpec =
        mcpServers.find((s) => s.id === instance.server_spec_id) || null;
      if (!serverSpec) {
        setEditError(tMcp("errors.specNotFound"));
        return;
      }
      setSelectedServer(serverSpec);
      setIsEditingInstance(true);
      setEditingInstanceId(instanceId);
      setInstanceName(instance.name || "");
      setInstanceDescription(instance.description || "");
      const env =
        (instance.json_spec?.environment as Record<string, string>) || {};
      setEnvVars(env);
      setValidationResult(null);
      setSheetError(null);
      setConfigureServerSheetOpen(true);
    } catch (e) {
      console.error("Failed to open MCP instance edit form", e);
      setEditError(`${t("create.loadInstanceFailed")}: ${formatApiError(e)}`);
    }
  };

  // One list of the workspace's connections, of both kinds (ADR-0071). The
  // agent payload still keeps each kind's settings apart, so a pick lands in
  // the kind's own form field.
  const connectionItems: ToolConnection[] = [
    ...activeInstances.map((instance) => ({
      id: instance.id,
      kind: "mcp" as const,
      name: instance.name || instance.id,
      instance,
    })),
    ...openapiConnections.map((connection) => ({
      id: connection.id,
      kind: "openapi" as const,
      name: connection.name,
      connection,
    })),
  ].sort((a, b) => a.name.localeCompare(b.name));
  const selectedConnectionIds = [
    ...toolFields.map((item) => item.mcp_server_id),
    ...(openapiFields ?? []).map((field) => field.openapi_connection_id),
  ];

  const note = useMemo(() => <p>{t("create.agentToolsLead")}</p>, [t]);

  const title = useMemo(
    () => (
      <FormLabel icon={Wrench} className="cursor-pointer">
        {t("create.agentTools")}
      </FormLabel>
    ),
    [t]
  );

  return (
    <>
      {/* Builtin Tools Section */}
      <AccordionControl
        id="tools"
        count={
          packs.filter(
            ({ toolsets }) =>
              pickedCount(selectedBuiltinTools, toolsets).picked > 0
          ).length +
          toolFields.length +
          (openapiFields?.length ?? 0)
        }
        accordionValue={accordionValue}
        setAccordionValue={setAccordionValue}
        title={title}
        noteInline
        note={note}
        mainControl={
          <ConfigSheet
            title={t("create.connections")}
            description={t("create.connectionsDescription")}
            triggerText={t("create.connection")}
            className="ml-auto"
            triggerVariant="primaryOutline"
            open={isSheetOpen}
            onOpenChange={setIsSheetOpen}
            panel
          >
            <PickerPanel
              title={t("create.connections")}
              description={t("create.connectionsDescription")}
              onSearch={setToolQuery}
              manageText={t("create.manageConnections")}
              manageHref="/connections"
            >
              <ConnectionsToolsTab
                query={toolQuery}
                connections={connectionItems}
                servers={mcpServers}
                selectedIds={selectedConnectionIds}
                onAdd={(item) =>
                  item.kind === "mcp"
                    ? handleAddTools([item.instance])
                    : handleAddOpenapiConnection(item.connection)
                }
                onRemove={(item) =>
                  item.kind === "mcp"
                    ? handleRemoveTool(item.id)
                    : handleRemoveOpenapiConnection(item.id)
                }
                onConfigure={handleAddConfigurationTools}
                extractSubtitle={(item) => {
                  if (item.kind === "openapi") {
                    return [
                      item.connection.base_url,
                      t("create.openapiOperations", {
                        count: item.connection.available_tools?.length ?? 0,
                      }),
                    ]
                      .filter(Boolean)
                      .join(" · ");
                  }
                  const res = resolveMcpRef(
                    item.id,
                    activeInstances,
                    mcpServers
                  );
                  return res.status === "instance"
                    ? (res.server?.name ?? null)
                    : null;
                }}
                renderAvatar={(item) =>
                  item.kind === "openapi" ? (
                    <OpenAPIConnectionMark
                      connection={item.connection}
                      className="h-8 w-8 rounded-[9px] text-[10px]"
                    />
                  ) : (
                    <EntityMark
                      identity={mcpRefIdentity(
                        item.id,
                        activeInstances,
                        mcpServers
                      )}
                      className="h-8 w-8 shrink-0 rounded-[9px]"
                    />
                  )
                }
                renderExpanded={(item) =>
                  item.kind === "openapi"
                    ? renderOpenapiOperations(item.id)
                    : null
                }
                // Each kind loads on its own: one failing still lists the
                // other, with the failure said inline.
                loading={
                  loadingOpenapiConnections && connectionItems.length === 0
                }
                failed={Boolean(openapiLoadError) && mcpInstancesFailed}
                onRefresh={loadOpenapiConnections}
                loadErrors={
                  <>
                    {mcpInstancesFailed && (
                      <SectionLoadError
                        message={t("create.loadMcpConnectionsFailed")}
                      />
                    )}
                    {openapiLoadError && (
                      <SectionLoadError
                        message={openapiLoadError}
                        onRetry={loadOpenapiConnections}
                      />
                    )}
                  </>
                }
              />
            </PickerPanel>
          </ConfigSheet>
        }
      >
        <div className="space-y-2">
          {packs.length > 0 && (
            <ToolPacks
              packs={packs}
              selected={selectedBuiltinTools}
              onChange={onBuiltinToolsChange}
              control={control}
              setValue={setValue}
            />
          )}
          <SelectedItems
            count={
              toolFields.length +
              (openapiFields?.length ?? 0) +
              missingConnections.length
            }
            empty={t("create.connectionsEmpty")}
          >
            {toolFields.map((item, index) => {
              const trigger = resolveInstanceTrigger(item.mcp_server_id);
              const allowed = watchedMcpConfigs?.[index]?.allowed_tools ?? null;
              const tools = trigger.available_tools;
              const key = `mcp-${item.mcp_server_id}`;
              return (
                <SelectedItemRow
                  key={key}
                  open={openTools.includes(key)}
                  onOpenChange={() => toggleTool(key)}
                  avatar={
                    <EntityMark
                      identity={trigger.identity}
                      className="h-6 w-6 shrink-0 rounded-md"
                    />
                  }
                  title={trigger.name}
                  badge={
                    <ConnectionKindBadge kind="mcp" className="self-center" />
                  }
                  subtitle={trigger.description}
                  end={
                    tools.length > 0 &&
                    countLabel(
                      enabledMcpToolCount(tools, allowed),
                      tools.length
                    )
                  }
                  actionCount={1}
                  actions={
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      onClick={() => editTool(index)}
                      className="h-7 w-7 text-muted-foreground hover:text-foreground"
                      aria-label={t("create.editTool", { name: trigger.name })}
                    >
                      <Pencil className="h-3.5 w-3.5" />
                    </Button>
                  }
                  removeLabel={t("create.removeTool", { name: trigger.name })}
                  onRemove={() => removeTool(index)}
                >
                  <McpToolSettings
                    id={key}
                    instanceId={trigger.id}
                    tools={tools}
                    allowed={allowed}
                    onAllToolsChange={(all) =>
                      setValue(
                        `tools_config.mcp_server_configs.${index}.allowed_tools`,
                        all ? null : (initialMcpAllowedTools(tools) ?? [])
                      )
                    }
                    onToolStateChange={(toolName, state) =>
                      handleMcpToolState(index, tools, toolName, state)
                    }
                  />
                </SelectedItemRow>
              );
            })}

            {(openapiFields ?? []).map((item, index) => {
              const connection = openapiConnections.find(
                (c) => c.id === item.openapi_connection_id
              );
              const displayName =
                item.openapi_connection_name ||
                connection?.name ||
                item.openapi_connection_id;
              const allowedTools =
                watchedOpenapiConfigs?.[index]?.allowed_tools ?? null;
              const allTools = connection?.available_tools || [];
              const activeCount =
                allowedTools === null ? allTools.length : allowedTools.length;
              const key = `openapi-${item.openapi_connection_id}`;
              return (
                <SelectedItemRow
                  key={key}
                  open={openTools.includes(key)}
                  onOpenChange={() => toggleTool(key)}
                  avatar={
                    <OpenAPIConnectionMark
                      connection={
                        connection ?? { base_url: null, name: displayName }
                      }
                    />
                  }
                  title={displayName}
                  badge={
                    <ConnectionKindBadge
                      kind="openapi"
                      className="self-center"
                    />
                  }
                  subtitle={connection?.base_url}
                  end={
                    allTools.length > 0 &&
                    countLabel(activeCount, allTools.length)
                  }
                  removeLabel={t("create.removeTool", { name: displayName })}
                  onRemove={() => removeOpenapiTool?.(index)}
                >
                  <div className="flex items-center gap-2">
                    <Switch
                      id={`${key}-all-tools`}
                      size="xs"
                      checked={allowedTools === null}
                      onCheckedChange={(all) =>
                        handleOpenapiAllTools(index, all)
                      }
                    />
                    <label
                      htmlFor={`${key}-all-tools`}
                      className="cursor-pointer text-caption text-foreground"
                    >
                      {t("create.allToolsIncludingNew")}
                    </label>
                  </div>
                  {renderOpenapiOperations(item.openapi_connection_id, true)}
                </SelectedItemRow>
              );
            })}
            {missingConnections.map((tool) => (
              <SelectedItemRow
                key={`connection-${tool.name}`}
                avatar={
                  <EntityAvatar
                    hue={deterministicHue(tool.name)}
                    size={24}
                    iconScale={0.45}
                    icon={<Plug strokeWidth={1.85} />}
                    aria-hidden
                  />
                }
                title={<span className="opacity-60">{tool.name}</span>}
                subtitle={t("create.connectionMissing")}
                removeLabel={t("create.removeTool", { name: tool.name })}
                onRemove={() => removeMissingConnection(tool.name)}
              />
            ))}
          </SelectedItems>
        </div>
      </AccordionControl>

      {editError && <FormError className="mt-2">{editError}</FormError>}
      {getNestedErrorMessage(errors, "tools_config.mcp_server_configs") && (
        <p className="form-error">
          {getNestedErrorMessage(errors, "tools_config.mcp_server_configs")}
        </p>
      )}
      {getNestedErrorMessage(errors, "tools_config.builtin_tools") && (
        <p className="form-error">
          {getNestedErrorMessage(errors, "tools_config.builtin_tools")}
        </p>
      )}
      {getNestedErrorMessage(errors, "tools_config") && (
        <p className="form-error">
          {getNestedErrorMessage(errors, "tools_config")}
        </p>
      )}

      {/* Configure Server Sheet overlay */}
      <ConfigSheet
        className="md:min-w-[500px]"
        title={
          selectedServer
            ? t(
                isEditingInstance
                  ? "create.editInstanceTitle"
                  : "create.configureInstanceTitle",
                { name: selectedServer.name }
              )
            : t("create.configureMcpServer")
        }
        description={selectedServer?.description || ""}
        triggerClassName="hidden"
        open={configureServerSheetOpen}
        onOpenChange={setConfigureServerSheetOpen}
      >
        {selectedServer && (
          <div className="flex flex-col gap-4 overflow-y-auto pb-4">
            {sheetError && <FormError>{sheetError}</FormError>}
            {validationResult &&
              (validationResult.valid ? (
                <p className="text-caption text-muted-foreground">
                  {tMcp("success.valid")}
                </p>
              ) : (
                <FormError>
                  {tMcp("warnings.hasErrors", {
                    count: validationResult.errors?.length || 0,
                  })}
                  {validationResult.errors?.length
                    ? `: ${validationResult.errors.join(", ")}`
                    : ""}
                </FormError>
              ))}
            <MCPInstanceConfigForm
              renderAsForm={false}
              server={selectedServer}
              instanceName={instanceName}
              instanceDescription={instanceDescription}
              envVars={envVars}
              onChangeName={(value) => {
                setInstanceName(value);
                setSheetError(null);
              }}
              onChangeDescription={(value) => {
                setInstanceDescription(value);
                setSheetError(null);
              }}
              onChangeEnvVar={(name, value) => {
                setEnvVars((prev) => ({ ...prev, [name]: value }));
                setSheetError(null);
                if (validationResult) setValidationResult(null);
              }}
              onValidate={async () => {
                if (!selectedServer) return;
                setIsChecking(true);
                setSheetError(null);
                try {
                  const check = await checkMCPServerInstanceConfiguration({
                    json_spec: {
                      image: selectedServer.docker_image_url,
                      port: 8000,
                      environment: envVars,
                    },
                  });
                  if (check.error) {
                    setSheetError(
                      apiErrorMessage(check, tMcp("errors.validateFailed"))
                    );
                  } else {
                    setValidationResult(
                      check.data as {
                        valid: boolean;
                        errors: string[];
                        warnings: string[];
                      } | null
                    );
                  }
                } catch (err) {
                  console.error("MCP instance validation failed", err);
                  setSheetError(
                    `${tMcp("errors.validateFailed")}: ${formatApiError(err)}`
                  );
                } finally {
                  setIsChecking(false);
                }
              }}
              onForceCreate={
                isEditingInstance
                  ? undefined
                  : async () => {
                      if (!selectedServer) return;
                      setIsCreating(true);
                      setSheetError(null);
                      try {
                        const res = await createMCPServerInstance({
                          name: instanceName,
                          description: instanceDescription,
                          server_spec_id: selectedServer.id,
                          json_spec: {
                            image: selectedServer.docker_image_url,
                            port: 8000,
                            environment: envVars,
                          },
                        });
                        if (res.error) {
                          setSheetError(
                            apiErrorMessage(res, tMcp("errors.createFailed"))
                          );
                          return;
                        }
                        if (res.data?.id) {
                          const created = res.data;
                          setActiveInstances((prev) => {
                            const exists = prev.some(
                              (i) => i.id === created.id
                            );
                            return exists ? prev : [created, ...prev];
                          });
                          appendTool([
                            {
                              mcp_server_id: created.id,
                              allowed_tools: initialMcpAllowedTools(
                                createdInstanceTools(created)
                              ),
                            },
                          ]);
                        }
                        setConfigureServerSheetOpen(false);
                      } catch (err) {
                        console.error("MCP instance creation failed", err);
                        setSheetError(
                          `${tMcp("errors.createFailed")}: ${formatApiError(err)}`
                        );
                      } finally {
                        setIsCreating(false);
                      }
                    }
              }
              onSubmit={async () => {
                if (!selectedServer) return;
                if (!isEditingInstance) {
                  if (!validationResult) {
                    setSheetError(tMcp("warnings.validateFirst"));
                    return;
                  }
                  if (!validationResult.valid) {
                    setSheetError(tMcp("errors.validationFailedForceCreate"));
                    return;
                  }
                }
                setIsCreating(true);
                setSheetError(null);
                try {
                  if (isEditingInstance && editingInstanceId) {
                    const payload = {
                      name: instanceName,
                      description: instanceDescription,
                      json_spec: {
                        image: selectedServer.docker_image_url,
                        port: 8000,
                        environment: envVars,
                      },
                    };
                    const updated = await updateMCPServerInstance(
                      editingInstanceId,
                      payload
                    );
                    if (updated.error) {
                      setSheetError(
                        apiErrorMessage(
                          updated,
                          t("create.updateInstanceFailed")
                        )
                      );
                      return;
                    }
                    setActiveInstances((prev) =>
                      prev.map((i) =>
                        i.id === editingInstanceId
                          ? {
                              ...i,
                              name: instanceName,
                              description: instanceDescription,
                              json_spec: payload.json_spec,
                            }
                          : i
                      )
                    );
                  } else {
                    const res = await createMCPServerInstance({
                      name: instanceName,
                      description: instanceDescription,
                      server_spec_id: selectedServer.id,
                      json_spec: {
                        image: selectedServer.docker_image_url,
                        port: 8000,
                        environment: envVars,
                      },
                    });
                    if (res.error) {
                      setSheetError(
                        apiErrorMessage(res, tMcp("errors.createFailed"))
                      );
                      return;
                    }
                    if (res.data?.id) {
                      const created = res.data;
                      setActiveInstances((prev) => {
                        const exists = prev.some((i) => i.id === created.id);
                        return exists ? prev : [created, ...prev];
                      });
                      appendTool([
                        {
                          mcp_server_id: created.id,
                          allowed_tools: initialMcpAllowedTools(
                            createdInstanceTools(created)
                          ),
                        },
                      ]);
                    }
                  }
                  setConfigureServerSheetOpen(false);
                  setIsEditingInstance(false);
                  setEditingInstanceId(null);
                } catch (err) {
                  console.error("MCP instance save failed", err);
                  setSheetError(
                    `${
                      isEditingInstance
                        ? t("create.updateInstanceFailed")
                        : tMcp("errors.createFailed")
                    }: ${formatApiError(err)}`
                  );
                } finally {
                  setIsCreating(false);
                }
              }}
              submitDisabled={
                isCreating ||
                !instanceName.trim() ||
                (!isEditingInstance &&
                  (validationResult ? !validationResult.valid : false))
              }
              validateDisabled={isChecking || !instanceName.trim()}
              validateLoading={isChecking}
              forceCreateDisabled={
                isEditingInstance || isCreating || !instanceName.trim()
              }
              submitLabel={
                isCreating
                  ? isEditingInstance
                    ? tMcp("actions.updating")
                    : tMcp("actions.creating")
                  : isEditingInstance
                    ? tMcp("actions.updateInstance")
                    : tMcp("actions.createInstance")
              }
              extraActions={
                <Button
                  variant="outline"
                  onClick={() => setConfigureServerSheetOpen(false)}
                  disabled={isCreating}
                  type="button"
                >
                  {tCommon("cancel")}
                </Button>
              }
            />
          </div>
        )}
      </ConfigSheet>
    </>
  );
};

export default ToolConfig;
