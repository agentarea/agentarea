"use client";

import React from "react";
import type {
  AgentPresetResponse,
  McpServerInstanceResponse,
  McpServerResponse,
  ModelInstanceResponse,
} from "@/api/client/types.gen";
import type { StreamOptions } from "@/app/w/[workspace]/(main)/triggers/create/streamOptions";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import AgentForm from "../shared/AgentForm";
import type { DelegationData } from "../shared/useAgentData";
import type { WorkspaceToolVerdicts } from "../shared/workspaceToolPolicy";
import { addAgent, type AddAgentFormState } from "./actions";
import type { AgentFormValues } from "./types";
import { startingTools, type Toolset } from "./utils/toolPacks";

type MCPServer = McpServerResponse;
type LLMModelInstance = ModelInstanceResponse;

export default function CreateAgentClient({
  suggestedName,
  mcpServers,
  llmModelInstances,
  mcpInstanceList,
  mcpInstancesFailed,
  builtinTools,
  toolVerdicts,
  presets,
  streams,
  delegation,
}: {
  suggestedName: string;
  mcpServers: MCPServer[];
  llmModelInstances: LLMModelInstance[];
  mcpInstanceList: McpServerInstanceResponse[];
  mcpInstancesFailed?: boolean;
  builtinTools: Toolset[];
  toolVerdicts: WorkspaceToolVerdicts;
  presets: AgentPresetResponse[] | null;
  streams: StreamOptions;
  delegation: DelegationData;
}) {
  const router = useWorkspaceRouter();

  const handleSubmit = async (data: AgentFormValues) => {
    // RHF already holds a typed object — pass it straight to the server action.
    // No FormData serialization/reconstruction round-trip.
    return await addAgent(data);
  };

  const handleSuccess = (result: AddAgentFormState) => {
    const createdRef = result.fieldValues?.id;
    if (createdRef) {
      router.push(`/agents/${createdRef}`);
    }
  };

  return (
    <AgentForm
      mcpServers={mcpServers}
      llmModelInstances={llmModelInstances}
      mcpInstanceList={mcpInstanceList}
      mcpInstancesFailed={mcpInstancesFailed}
      builtinTools={builtinTools}
      toolVerdicts={toolVerdicts}
      create={{ presets, streams }}
      delegation={delegation}
      initialData={{
        name: suggestedName,
        description: "",
        instruction: "",
        model_id: "",
        client_id: "",
        tools_config: {
          mcp_server_configs: [],
          builtin_tools: startingTools(builtinTools),
          openapi_configs: [],
        },
        planning: false,
        skills: [],
        triggers: [],
      }}
      onSubmit={handleSubmit}
      submitButtonText="Create Agent"
      submitButtonLoadingText="Creating..."
      onSuccess={handleSuccess}
      isLoading={false}
    />
  );
}
