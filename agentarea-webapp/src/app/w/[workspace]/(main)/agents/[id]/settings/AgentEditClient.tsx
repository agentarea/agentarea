"use client";

import { useTranslations } from "next-intl";
import { Sparkles } from "lucide-react";
import type {
  McpServerInstanceResponse,
  McpServerResponse,
  ModelInstanceResponse,
} from "@/api/client/types.gen";
import { ChatWelcome } from "@/components/Chat/componets/ChatWelcome";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import type { AgentFormValues } from "../../create/types";
import type { Toolset } from "../../create/utils/toolPacks";
import AgentForm from "../../shared/AgentForm";
import type { A2AAccess, AgentFormSection } from "../../shared/AgentForm";
import type { DelegationData } from "../../shared/useAgentData";
import type { WorkspaceToolVerdicts } from "../../shared/workspaceToolPolicy";
import { updateAgentSettings } from "./actions";

type MCPServer = McpServerResponse;
type LLMModelInstance = ModelInstanceResponse;

interface AgentEditClientProps {
  agentId: string;
  agentName: string;
  mcpServers: MCPServer[];
  llmModelInstances: LLMModelInstance[];
  mcpInstanceList: McpServerInstanceResponse[];
  mcpInstancesFailed?: boolean;
  builtinTools: Toolset[];
  toolVerdicts: WorkspaceToolVerdicts;
  initialData: Partial<AgentFormValues>;
  delegation: DelegationData;
  a2aAccess: A2AAccess | null;
  sections: AgentFormSection[];
}

export default function AgentEditClient({
  agentId,
  agentName,
  mcpServers,
  llmModelInstances,
  mcpInstanceList,
  mcpInstancesFailed,
  builtinTools,
  toolVerdicts,
  initialData,
  delegation,
  a2aAccess,
  sections,
}: AgentEditClientProps) {
  const router = useWorkspaceRouter();

  const handleSubmit = async (formData: AgentFormValues) => {
    const result = await updateAgentSettings(agentId, formData);
    if (!result.errors) {
      // Refresh layout to update agent name in breadcrumb
      router.refresh();
    }
    return result;
  };

  const t = useTranslations("AgentsPage.descriptionPage");

  const welcomeComponent = (
    <ChatWelcome
      icon={Sparkles}
      variant="neutral"
      size="sm"
      animate={false}
      titleClassName="text-muted-foreground opacity-70"
      title={t("titleNewTask", { agentName })}
    />
  );

  return (
    <AgentForm
      className="pl-5"
      mcpServers={mcpServers}
      llmModelInstances={llmModelInstances}
      mcpInstanceList={mcpInstanceList}
      mcpInstancesFailed={mcpInstancesFailed}
      builtinTools={builtinTools}
      toolVerdicts={toolVerdicts}
      initialData={initialData}
      agentId={agentId}
      delegation={delegation}
      a2aAccess={a2aAccess}
      sections={sections}
      onSubmit={handleSubmit}
      submitButtonText="Save Changes"
      submitButtonLoadingText="Saving..."
      isLoading={false}
      placeholder={t("placeholderNewTask", { agentName })}
      welcomeComponent={welcomeComponent}
    />
  );
}
