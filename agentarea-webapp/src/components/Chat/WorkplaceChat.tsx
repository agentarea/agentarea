"use client";

import React, { useState } from "react";
import { useTranslations } from "next-intl";
import { Sparkles } from "lucide-react";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import type { RunOptions } from "@/lib/run-targets";
import type { TaskResourceRef } from "../ResourcePicker/TaskResourceAttach";
import type { BadgeSuggestion } from "./componets/BadgeSuggestions";
import { ChatWelcome } from "./componets/ChatWelcome";
import FullChat, {
  type Agent,
  type ProjectOption,
  type TaskPolicyOption,
} from "./FullChat";

interface WorkplaceChatProps {
  initialAgent: Agent;
  /** Text the composer opens with. */
  initialInput?: string;
  /** Connections attached when the chat opens. */
  initialConnections?: TaskResourceRef[];
  availableAgents: Agent[];
  availableProjects?: ProjectOption[];
  availableTaskPolicies?: TaskPolicyOption[];
  runOptions?: RunOptions | null;
  badgeSuggestions?: BadgeSuggestion[] | Promise<BadgeSuggestion[]>;
}

/**
 * Client wrapper for FullChat that handles agent switching
 * Receives initial agent and available agents from server
 */
export function WorkplaceChat({
  initialAgent,
  initialInput,
  initialConnections,
  availableAgents,
  availableProjects,
  availableTaskPolicies,
  runOptions,
  badgeSuggestions,
}: WorkplaceChatProps) {
  const t = useTranslations("Workplace.hero");
  const router = useWorkspaceRouter();
  const [selectedAgent, setSelectedAgent] = useState<Agent>(initialAgent);

  // The chat starts without a task in the URL. Once the first message creates
  // one, its own page takes over: that has the header a running task needs
  // (pause, stop, its browser), and its stream replays from the start.
  const handleTaskCreated = (taskId: string) =>
    router.replace(`/tasks/${taskId}`);

  return (
    <FullChat
      agent={selectedAgent}
      initialInput={initialInput}
      initialConnections={initialConnections}
      availableAgents={availableAgents}
      onAgentChange={setSelectedAgent}
      availableProjects={availableProjects}
      availableTaskPolicies={availableTaskPolicies}
      runOptions={runOptions}
      startCentered
      badgeSuggestions={badgeSuggestions}
      welcomeComponent={<ChatWelcome icon={Sparkles} title={t("title")} />}
      onTaskCreated={handleTaskCreated}
    />
  );
}
